package liteapp

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"wx_channel/internal/assets"
)

//go:embed capture.py
var helperSource []byte

//go:embed native.js
var agentSource []byte

//go:embed page.js
var pageSource []byte

//go:embed route.js
var routeSource []byte

//go:embed batch.js
var batchPageSource []byte

func pageScript() []byte {
	batch := bytes.Replace(batchPageSource, []byte("/*__WX_DOWNLOAD_JS__*/"), assets.DownloadJS, 1)
	batch = bytes.Replace(batch, []byte("/*__WX_BATCH_DOWNLOAD_JS__*/"), assets.BatchDownloadJS, 1)
	return bytes.Join([][]byte{assets.DownloadUIJS, batch, pageSource}, []byte("\n"))
}

//go:embed native_pages.js
var pageAgentSource []byte

//go:embed search.js
var searchPageSource []byte

type PageDownload struct {
	RequestID       string `json:"request_id"`
	RecordID        string `json:"record_id"`
	Raw             string `json:"raw"`
	ForceRedownload bool   `json:"force_redownload,omitempty"`
	Cancel          bool   `json:"cancel,omitempty"`
	SourceURL       string `json:"source_url,omitempty"`
}

type Options struct {
	Python   string
	FridaDir string
}

// Status contains no raw responses, URLs, tokens, keys, or current-video claim.
type Status struct {
	State            string `json:"state"`
	PID              int    `json:"pid,omitempty"`
	Responses        int    `json:"responses"`
	Records          int    `json:"records"`
	LastCaptureAt    string `json:"last_capture_at,omitempty"`
	ReadFailures     int    `json:"read_failures"`
	PageButtons      int    `json:"page_buttons"`
	PageCandidates   int    `json:"page_candidates"`
	PageExecutions   int    `json:"page_executions"`
	PageReadFailures int    `json:"page_read_failures"`
	SearchReady      bool   `json:"search_ready"`
	SearchPages      int    `json:"search_pages"`
}

type Bridge struct {
	options     Options
	accept      func(string, time.Time) (int, error)
	mu          sync.RWMutex
	status      Status
	download    func(context.Context, PageDownload) error
	pageRequest func(PageDownload)
	search      *searchCalls
}

// SetPageDownloader enables page controls only when the app owns a downloader.
// Call before Run; no extra HTTP endpoint, credentials or global setting is used.
func (b *Bridge) SetPageDownloader(download func(context.Context, PageDownload) error) {
	b.download = download
}

func New(options Options, accept func(string, time.Time) (int, error)) *Bridge {
	state := "disabled"
	if options.Python != "" {
		state = "starting"
	}
	return &Bridge{options: options, accept: accept, status: Status{State: state}, search: &searchCalls{}}
}

func (b *Bridge) Snapshot() Status {
	b.mu.RLock()
	status := b.status
	b.mu.RUnlock()
	status.SearchReady, status.SearchPages = b.search.available()
	return status
}
func (b *Bridge) state(state string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.status.State = state
	if state != "ready" {
		b.status.PageButtons = 0
	}
}

// Run owns the child and agents until shutdown. Explicit executable/dependency
// paths avoid silently installing or depending on a developer's cache directory.
func (b *Bridge) Run(ctx context.Context) error {
	if b.options.Python == "" {
		return nil
	}
	if runtime.GOOS != "windows" {
		b.state("unsupported_platform")
		return errors.New("LiteApp capture requires Windows")
	}
	for _, path := range []string{b.options.Python, b.options.FridaDir} {
		if !filepath.IsAbs(path) {
			b.state("invalid_options")
			return errors.New("LiteApp capture requires absolute Python and Frida paths")
		}
		if _, err := os.Stat(path); err != nil {
			b.state("invalid_options")
			return errors.New("LiteApp capture runtime path is unavailable")
		}
	}
	dir, err := os.MkdirTemp("", "wx-channel-liteapp-*")
	if err != nil {
		b.state("helper_failed")
		return errors.New("create LiteApp helper directory failed")
	}
	defer os.RemoveAll(dir)
	for name, data := range map[string][]byte{"capture.py": helperSource, "native.js": agentSource, "route.js": routeSource, "page.js": pageScript(), "native_pages.js": pageAgentSource, "search.js": searchPageSource} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			b.state("helper_failed")
			return errors.New("write LiteApp helper failed")
		}
	}
	cmd := exec.Command(b.options.Python, "-u", filepath.Join(dir, "capture.py"), "--frida-dir", b.options.FridaDir)
	if b.download != nil {
		cmd.Args = append(cmd.Args, "--page-buttons")
	}
	hideWindow(cmd)
	cmd.Stderr = io.Discard // Never forward a Frida exception containing raw values.
	input, err := cmd.StdinPipe()
	if err != nil {
		b.state("helper_failed")
		return errors.New("open LiteApp control pipe failed")
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		b.state("helper_failed")
		return errors.New("open LiteApp response pipe failed")
	}
	if err := cmd.Start(); err != nil {
		b.state("helper_failed")
		return errors.New("start LiteApp helper failed")
	}
	var stopOnce sync.Once
	var inputMu sync.Mutex
	b.search.start(func(value any) error {
		body, err := json.Marshal(value)
		if err != nil {
			return err
		}
		inputMu.Lock()
		defer inputMu.Unlock()
		_, err = input.Write(append(body, '\n'))
		return err
	})
	defer b.search.stop()
	stop := func() {
		stopOnce.Do(func() { inputMu.Lock(); defer inputMu.Unlock(); input.Write([]byte("stop\n")); input.Close() })
	}
	processDone := make(chan struct{})
	stopCtx, requestStop := context.WithCancel(ctx)
	defer requestStop()
	downloads := newPageDownloads(stopCtx, b.download, func(id, state string) {
		body, _ := json.Marshal(map[string]string{"request_id": id, "state": state})
		inputMu.Lock()
		defer inputMu.Unlock()
		input.Write(append(body, '\n'))
	})
	b.pageRequest = downloads.accept
	stopWatchDone := make(chan struct{})
	go func() {
		defer close(stopWatchDone)
		select {
		case <-stopCtx.Done():
		case <-processDone:
			return
		}
		stop()
		timer := time.NewTimer(15 * time.Second)
		defer timer.Stop()
		select {
		case <-timer.C:
			cmd.Process.Kill()
		case <-processDone:
		}
	}()
	readErr := b.consume(output)
	requestStop()
	downloads.wg.Wait()
	waitErr := cmd.Wait()
	close(processDone)
	<-stopWatchDone
	if ctx.Err() != nil {
		b.state("stopped")
		return nil
	}
	if readErr != nil {
		b.state("capture_failed")
		return readErr
	}
	if waitErr != nil {
		return fmt.Errorf("LiteApp helper exited: %s", b.Snapshot().State)
	}
	b.state("stopped")
	return nil
}

func (b *Bridge) consume(input io.Reader) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64<<10), 16<<20)
	for scanner.Scan() {
		var event struct {
			Kind            string `json:"kind"`
			PID             int    `json:"pid"`
			Raw             string `json:"raw"`
			ObservedAt      string `json:"observed_at"`
			ReadFailures    int    `json:"read_failures"`
			Mounted         int    `json:"mounted"`
			RequestID       string `json:"request_id"`
			RecordID        string `json:"record_id"`
			Candidates      int    `json:"candidates"`
			Executions      int    `json:"executions"`
			SearchReady     int    `json:"search_ready"`
			Error           string `json:"error"`
			ForceRedownload bool   `json:"force_redownload"`
			Cancel          bool   `json:"cancel"`
			SourceURL       string `json:"source_url"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			return errors.New("invalid LiteApp helper protocol")
		}
		if event.Kind == "response" {
			stamp, err := time.Parse(time.RFC3339Nano, event.ObservedAt)
			if err != nil || stamp.IsZero() || stamp.After(time.Now().Add(time.Minute)) || len(event.Raw) > maxResponseBytes {
				return errors.New("invalid LiteApp response envelope")
			}
			count, err := b.accept(event.Raw, stamp)
			if err != nil {
				return errors.New("LiteApp response could not be saved")
			}
			b.mu.Lock()
			b.status.Responses++
			b.status.Records += count
			if count > 0 {
				b.status.LastCaptureAt = stamp.UTC().Format(time.RFC3339Nano)
			}
			b.mu.Unlock()
			continue
		}
		if event.Kind == "page_download" {
			if event.RequestID == "" || len(event.RequestID) > 100 || event.RecordID == "" || len(event.RecordID) > 32 || len(event.Raw) > 65536 || len(event.SourceURL) > 2048 {
				return errors.New("invalid LiteApp page request")
			}
			if b.pageRequest != nil {
				b.pageRequest(PageDownload{RequestID: event.RequestID, RecordID: event.RecordID, Raw: event.Raw, ForceRedownload: event.ForceRedownload, Cancel: event.Cancel, SourceURL: event.SourceURL})
			}
			continue
		}
		if event.Kind == "search_response" {
			b.search.complete(event.RequestID, event.Raw, event.Error)
			continue
		}
		if event.Kind == "page_health" {
			b.search.health(event.SearchReady)
		}
		if event.Kind != "ready" && (event.Kind == "detached" || event.Kind == "attach_failed" || event.Kind == "agent_error" || event.Kind == "capture_overflow" || event.Kind == "stopped" || event.Kind == "unsupported_runtime") {
			b.search.health(0)
		}
		b.mu.Lock()
		switch event.Kind {
		case "starting", "waiting_process", "waiting_restart", "attaching", "ready", "detached", "unsupported_runtime", "attach_failed", "dependency_unavailable", "agent_error", "helper_failed", "capture_overflow", "stopped":
			b.status.State = event.Kind
			b.status.PID = event.PID
			if event.Kind != "ready" {
				b.status.PageButtons = 0
			}
		case "health":
			b.status.ReadFailures = event.ReadFailures
		case "page_health":
			b.status.PageButtons = event.Mounted
			b.status.PageCandidates = event.Candidates
			b.status.PageExecutions = event.Executions
			b.status.PageReadFailures = event.ReadFailures
		default:
			b.mu.Unlock()
			return errors.New("unknown LiteApp helper event")
		}
		b.mu.Unlock()
	}
	if scanner.Err() != nil {
		return errors.New("LiteApp helper response pipe failed")
	}
	return nil
}
