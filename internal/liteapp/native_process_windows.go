//go:build windows && amd64

package liteapp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var nativeKernel = windows.NewLazySystemDLL("kernel32.dll")
var nativeAlloc = nativeKernel.NewProc("VirtualAllocEx")
var nativeFree = nativeKernel.NewProc("VirtualFreeEx")
var nativeThread = nativeKernel.NewProc("CreateRemoteThread")
var nativeExitCode = nativeKernel.NewProc("GetExitCodeThread")

var errNativeBusy = errors.New("native LiteApp browser already has an active bridge")

// The kernel object exists for the lifetime of the owning helper, including
// across processes. An unowned mutex avoids Go thread-affinity requirements.
func nativeSessionLease(pid uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Local\wx-channel-liteapp-session-%d`, pid))
	if err != nil {
		return 0, err
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if handle != 0 {
			windows.CloseHandle(handle)
		}
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return 0, errNativeBusy
		}
		return 0, errors.New("create native LiteApp session lease failed")
	}
	return handle, nil
}

type nativeModule struct {
	base uintptr
	path string
}
type nativeTarget struct {
	pid     uint32
	modules map[string]nativeModule
}

func nativeModules(pid uint32) (map[string]nativeModule, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPMODULE|windows.TH32CS_SNAPMODULE32, pid)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	modules := map[string]nativeModule{}
	entry := windows.ModuleEntry32{Size: uint32(unsafe.Sizeof(windows.ModuleEntry32{}))}
	for err = windows.Module32First(snapshot, &entry); err == nil; err = windows.Module32Next(snapshot, &entry) {
		modules[strings.ToLower(windows.UTF16ToString(entry.Module[:]))] = nativeModule{base: entry.ModBaseAddr, path: windows.UTF16ToString(entry.ExePath[:])}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return modules, nil
}
func nativeCommandLine(process windows.Handle) (string, error) {
	var size uint32
	_ = windows.NtQueryInformationProcess(process, windows.ProcessCommandLineInformation, nil, 0, &size)
	if size < 16 || size > 65536 {
		return "", errors.New("native process command line is unavailable")
	}
	buffer := make([]byte, size)
	if err := windows.NtQueryInformationProcess(process, windows.ProcessCommandLineInformation, unsafe.Pointer(&buffer[0]), size, &size); err != nil {
		return "", err
	}
	length := uintptr(binary.LittleEndian.Uint16(buffer))
	address := uintptr(binary.LittleEndian.Uint64(buffer[8:]))
	begin := uintptr(unsafe.Pointer(&buffer[0]))
	if length%2 != 0 || address < begin || address+length < address || address+length > begin+uintptr(len(buffer)) {
		return "", errors.New("invalid native process command line")
	}
	text := buffer[address-begin : address-begin+length]
	units := make([]uint16, len(text)/2)
	for index := range units {
		units[index] = binary.LittleEndian.Uint16(text[index*2:])
	}
	return string(utf16.Decode(units)), nil
}
func nativeBrowsers() ([]nativeTarget, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	current, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	var targets []nativeTarget
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "WeChatAppEx.exe") {
			continue
		}
		process, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if openErr != nil {
			continue
		}
		line, lineErr := nativeCommandLine(process)
		var token windows.Token
		tokenErr := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token)
		sameUser := false
		if tokenErr == nil {
			user, e := token.GetTokenUser()
			sameUser = e == nil && user.User.Sid.Equals(current.User.Sid)
			token.Close()
		}
		windows.CloseHandle(process)
		if lineErr != nil || strings.Contains(line, "--type=") || !sameUser {
			continue
		}
		modules, moduleErr := nativeModules(entry.ProcessID)
		if moduleErr != nil || modules["flue.dll"].base == 0 {
			continue
		}
		targets = append(targets, nativeTarget{pid: entry.ProcessID, modules: modules})
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return targets, nil
}
func nativeRuntimeSupported(target nativeTarget) bool {
	flue, exists := target.modules["flue.dll"]
	if !exists || flue.base == 0 || flue.path == "" {
		return false
	}
	file, err := os.Open(flue.path)
	if err != nil {
		return false
	}
	defer file.Close()
	var header [64]byte
	if _, err = file.Read(header[:]); err != nil || header[0] != 'M' || header[1] != 'Z' {
		return false
	}
	return true
}
func nativeAllocate(process windows.Handle, bytes []byte) (uintptr, error) {
	if len(bytes) == 0 || len(bytes) > 2<<20 {
		return 0, errors.New("invalid native allocation size")
	}
	address, _, _ := nativeAlloc.Call(uintptr(process), 0, uintptr(len(bytes)), windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
	if address == 0 {
		return 0, errors.New("allocate native LiteApp control memory failed")
	}
	var written uintptr
	if err := windows.WriteProcessMemory(process, address, &bytes[0], uintptr(len(bytes)), &written); err != nil || written != uintptr(len(bytes)) {
		nativeRelease(process, address)
		return 0, errors.New("write native LiteApp control memory failed")
	}
	return address, nil
}
func nativeRelease(process windows.Handle, address uintptr) {
	if address != 0 {
		_, _, _ = nativeFree.Call(uintptr(process), address, 0, windows.MEM_RELEASE)
	}
}
func nativeStartThread(process windows.Handle, entry, argument uintptr) (windows.Handle, error) {
	handle, _, _ := nativeThread.Call(uintptr(process), 0, 0, entry, argument, 0, 0)
	if handle == 0 {
		return 0, errors.New("start native LiteApp thread failed")
	}
	return windows.Handle(handle), nil
}
func nativeWaitThread(thread windows.Handle, timeout time.Duration) (uint32, error) {
	result, err := windows.WaitForSingleObject(thread, uint32(timeout.Milliseconds()))
	if err != nil || result != windows.WAIT_OBJECT_0 {
		return 0, errors.New("native LiteApp thread is still running")
	}
	var code uint32
	ok, _, _ := nativeExitCode.Call(uintptr(thread), uintptr(unsafe.Pointer(&code)))
	if ok == 0 {
		return 0, errors.New("read native LiteApp thread state failed")
	}
	return code, nil
}
func nativeRemoteProc(target nativeTarget, name string) (uintptr, error) {
	address := nativeKernel.NewProc(name).Addr()
	var module windows.Handle
	if err := windows.GetModuleHandleEx(6, (*uint16)(unsafe.Pointer(address)), &module); err != nil {
		return 0, err
	}
	var path [windows.MAX_PATH]uint16
	if _, err := windows.GetModuleFileName(module, &path[0], uint32(len(path))); err != nil {
		return 0, err
	}
	remote, exists := target.modules[strings.ToLower(filepath.Base(windows.UTF16ToString(path[:])))]
	if !exists {
		return 0, errors.New("native system module unavailable")
	}
	return remote.base + (address - uintptr(module)), nil
}

type nativeInjection struct {
	process, worker windows.Handle
	module, config  uintptr
	target          nativeTarget
}

func nativeInject(target nativeTarget, dll, pipe, token string, startRVA uint32) (*nativeInjection, error) {
	for _, module := range target.modules {
		if strings.EqualFold(filepath.Clean(module.path), filepath.Clean(dll)) {
			return nil, errNativeBusy
		}
	}
	process, err := windows.OpenProcess(windows.PROCESS_CREATE_THREAD|windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_OPERATION|windows.PROCESS_VM_WRITE|windows.PROCESS_VM_READ|windows.SYNCHRONIZE, false, target.pid)
	if err != nil {
		return nil, errors.New("open native LiteApp browser process failed")
	}
	fail := func(err error) (*nativeInjection, error) { windows.CloseHandle(process); return nil, err }
	load, err := nativeRemoteProc(target, "LoadLibraryW")
	if err != nil {
		return fail(err)
	}
	pathUnits, err := windows.UTF16FromString(dll)
	if err != nil {
		return fail(errors.New("invalid native LiteApp DLL path"))
	}
	pathBytes := make([]byte, len(pathUnits)*2)
	for index, value := range pathUnits {
		binary.LittleEndian.PutUint16(pathBytes[index*2:], value)
	}
	remotePath, err := nativeAllocate(process, pathBytes)
	if err != nil {
		return fail(err)
	}
	thread, err := nativeStartThread(process, load, remotePath)
	if err != nil {
		nativeRelease(process, remotePath)
		return fail(err)
	}
	_, waitErr := nativeWaitThread(thread, 15*time.Second)
	windows.CloseHandle(thread)
	if waitErr != nil {
		return fail(waitErr)
	} // Retain the path buffer if the loader may still read it.
	nativeRelease(process, remotePath)
	modules, err := nativeModules(target.pid)
	if err != nil {
		return fail(err)
	}
	var module uintptr
	for _, candidate := range modules {
		if strings.EqualFold(filepath.Clean(candidate.path), filepath.Clean(dll)) {
			module = candidate.base
			break
		}
	}
	if module == 0 {
		return fail(errors.New("native LiteApp DLL did not load"))
	}
	injection := &nativeInjection{process: process, module: module, target: target}
	config := make([]byte, 584)
	binary.LittleEndian.PutUint32(config, 1)
	binary.LittleEndian.PutUint32(config[4:], uint32(os.Getpid()))
	pipeUnits, err := windows.UTF16FromString(pipe)
	if err != nil || len(pipeUnits) > 256 || len(token) > 63 {
		_ = injection.close()
		return nil, errors.New("invalid native LiteApp pipe configuration")
	}
	for index, value := range pipeUnits {
		binary.LittleEndian.PutUint16(config[8+index*2:], value)
	}
	copy(config[520:], token)
	injection.config, err = nativeAllocate(process, config)
	if err == nil {
		injection.worker, err = nativeStartThread(process, module+uintptr(startRVA), injection.config)
	}
	if err != nil {
		_ = injection.close()
		return nil, err
	}
	return injection, nil
}
func (injection *nativeInjection) close() error {
	defer windows.CloseHandle(injection.process)
	if injection.worker != 0 {
		defer windows.CloseHandle(injection.worker)
	}
	exited := func() bool {
		state, err := windows.WaitForSingleObject(injection.process, 0)
		return err == nil && state == windows.WAIT_OBJECT_0
	}
	if exited() {
		return nil
	} // Process termination already releases its memory.
	if injection.worker != 0 {
		code, err := nativeWaitThread(injection.worker, 10*time.Second)
		if err != nil || (code != 0 && code != nativeSafeStartFailure) {
			if exited() {
				return nil
			}
			return errNativeRetained
		}
	}
	nativeRelease(injection.process, injection.config)
	free, err := nativeRemoteProc(injection.target, "FreeLibrary")
	if err != nil {
		return err
	}
	thread, err := nativeStartThread(injection.process, free, injection.module)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(thread)
	code, err := nativeWaitThread(thread, 5*time.Second)
	if err != nil || code == 0 {
		return errors.New("unload native LiteApp DLL failed")
	}
	return nil
}
