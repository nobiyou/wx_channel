//go:build windows && amd64

package liteapp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Microsoft/go-winio"
	"github.com/google/uuid"
	"golang.org/x/sys/windows"
)

var errNativeUnsupported = errors.New("native LiteApp runtime is unsupported")

func runNativeTransport(ctx context.Context, dll string, buttons bool, controls <-chan []byte, emit func(any) error) error {
	if !filepath.IsAbs(dll) {
		return errors.New("native LiteApp DLL requires an absolute path")
	}
	if info, err := os.Stat(dll); err != nil || !info.Mode().IsRegular() {
		return errors.New("native LiteApp DLL is unavailable")
	}
	rva, err := nativeStartRVA(dll)
	if err != nil {
		return err
	}
	blocked := map[uint32]bool{}
	attempts := map[uint32]int{}
	for ctx.Err() == nil {
		targets, err := nativeBrowsers()
		if err != nil {
			return errors.New("discover native LiteApp browser processes failed")
		}
		sort.Slice(targets, func(i, j int) bool { return targets[i].pid < targets[j].pid })
		seen := map[uint32]bool{}
		for _, target := range targets {
			seen[target.pid] = true
		}
		for pid := range blocked {
			if !seen[pid] {
				delete(blocked, pid)
				delete(attempts, pid)
			}
		}
		if len(targets) == 0 {
			if err := emit(nativeWireEvent{Kind: "waiting_process"}); err != nil {
				return err
			}
		}
		for _, target := range targets {
			if blocked[target.pid] {
				continue
			}
			if !nativeRuntimeSupported(target) {
				blocked[target.pid] = true
				if err := emit(nativeWireEvent{Kind: "unsupported_runtime", PID: int(target.pid)}); err != nil {
					return err
				}
				continue
			}
			if err := emit(nativeWireEvent{Kind: "attaching", PID: int(target.pid)}); err != nil {
				return err
			}
			err := runNativeSession(ctx, target, dll, rva, buttons, controls, emit)
			if errors.Is(err, errNativeRetained) {
				return err
			}
			if ctx.Err() != nil {
				return err
			}
			if errors.Is(err, errNativeUnsupported) {
				blocked[target.pid] = true
				continue
			}
			if err != nil {
				attempts[target.pid]++
				if attempts[target.pid] >= 3 {
					blocked[target.pid] = true
				}
				if emitErr := emit(nativeWireEvent{Kind: "attach_failed", PID: int(target.pid)}); emitErr != nil {
					return emitErr
				}
			}
			break
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(3 * time.Second):
		}
	}
	return nil
}

func runNativeSession(ctx context.Context, target nativeTarget, dll string, rva uint32, buttons bool, controls <-chan []byte, emit func(any) error) (result error) {
	lease, err := nativeSessionLease(target.pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(lease)
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return errors.New("read native pipe identity failed")
	}
	name := `\\.\pipe\wx-channel-liteapp-` + uuid.NewString()
	listener, err := winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GA;;;" + user.User.Sid.String() + ")", InputBufferSize: 128 << 10, OutputBufferSize: 128 << 10})
	if err != nil {
		return errors.New("create private native LiteApp pipe failed")
	}
	defer listener.Close()
	type accepted struct {
		conn net.Conn
		err  error
	}
	connected := make(chan accepted, 1)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				connected <- accepted{err: err}
				return
			}
			file, ok := conn.(interface{ Fd() uintptr })
			var pid uint32
			if !ok || windows.GetNamedPipeClientProcessId(windows.Handle(file.Fd()), &pid) != nil || pid != target.pid {
				conn.Close()
				continue
			}
			connected <- accepted{conn: conn}
			return
		}
	}()
	acceptedOnce := false
	stopAccept := func() {
		listener.Close()
		if !acceptedOnce {
			reply := <-connected
			acceptedOnce = true
			if reply.conn != nil {
				reply.conn.Close()
			}
		}
	}
	defer stopAccept()
	token := uuid.NewString()
	injection, err := nativeInject(target, dll, name, token, rva)
	if err != nil {
		return err
	}
	var conn net.Conn
	select {
	case accepted := <-connected:
		acceptedOnce = true
		if accepted.err == nil {
			conn = accepted.conn
		}
	case <-ctx.Done():
	case <-time.After(10 * time.Second):
	}
	if conn == nil {
		stopAccept()
		if closeErr := injection.close(); closeErr != nil {
			return closeErr
		}
		return errors.New("native LiteApp DLL did not connect to its private pipe")
	}
	listener.Close()
	write := func(command nativeCommand) error {
		packet, err := encodeNativeCommand(command)
		if err != nil {
			return err
		}
		if err := conn.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
			return err
		}
		for len(packet) > 0 {
			count, err := conn.Write(packet)
			if err != nil || count == 0 {
				return errors.New("write native LiteApp command failed")
			}
			packet = packet[count:]
		}
		return nil
	}
	pages := newNativePages(token, buttons, write, emit)
	events := make(chan nativeWireEvent, 16)
	readErrors := make(chan error, 1)
	readerStop := make(chan struct{})
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		scanner := bufio.NewScanner(conn)
		scanner.Buffer(make([]byte, 64<<10), 16<<20)
		for scanner.Scan() {
			var event nativeWireEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil {
				readErrors <- errors.New("invalid native LiteApp event protocol")
				return
			}
			select {
			case events <- event:
			case <-readerStop:
				return
			}
		}
		if scanner.Err() != nil {
			readErrors <- errors.New("read native LiteApp pipe failed")
		} else {
			readErrors <- io.EOF
		}
	}()
	defer func() {
		pages.stopping = true
		for _, page := range pages.pages {
			page.due = time.Time{}
		}
		// Dispose page scripts while the verified main-thread execution hook is
		// still available. Their existing seven-second lease also covers EOF.
		if len(pages.pages) > 0 {
			deadline := time.Now().Add(time.Second)
			for time.Now().Before(deadline) {
				_ = pages.tick(time.Now())
				select {
				case event := <-events:
					_ = pages.receive(event, time.Now())
				case <-time.After(25 * time.Millisecond):
				}
			}
		}
		_ = write(nativeCommand{Kind: 2})
		conn.Close()
		close(readerStop)
		<-readerDone
		if err := injection.close(); err != nil {
			result = err
		}
	}()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-readErrors:
			if ctx.Err() != nil {
				return nil
			}
			return err
		case raw := <-controls:
			if err := pages.control(raw, time.Now()); err != nil {
				return err
			}
		case event := <-events:
			if err := pages.receive(event, time.Now()); err != nil {
				return err
			}
			if event.Kind == "unsupported_runtime" {
				return errNativeUnsupported
			}
			if event.Kind == "unload_deferred" {
				return errNativeRetained
			}
			if event.Kind == "stopped" {
				return nil
			}
		case now := <-ticker.C:
			if err := pages.tick(now); err != nil {
				return err
			}
		}
	}
}
