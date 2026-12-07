//go:build windows
// +build windows

package main

import (
	"io"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// winGuard keeps a named mutex open for the lifetime of the process. Windows
// releases it automatically when the process exits, so it cannot go stale like
// the PID file can.
type winGuard struct {
	handle syscall.Handle
}

func acquirePlatformGuard() (io.Closer, error) {
	name, err := syscall.UTF16PtrFromString(mutexName())
	if err != nil {
		return nil, err
	}

	handle, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return nil, callErr
	}
	if errno, isErrno := callErr.(syscall.Errno); isErrno && errno == syscall.ERROR_ALREADY_EXISTS {
		_ = syscall.CloseHandle(syscall.Handle(handle))
		return nil, errInstanceHeld
	}
	return &winGuard{handle: syscall.Handle(handle)}, nil
}

func (g *winGuard) Close() error {
	if g == nil {
		return nil
	}
	return syscall.CloseHandle(g.handle)
}

// mutexName scopes the guard to the current user so two users logged into the
// same session do not block each other.
func mutexName() string {
	name := `Local\hyprhaven-single-instance`
	user := strings.NewReplacer(`\`, "_", `/`, "_", ":", "_").Replace(os.Getenv("USERNAME"))
	if user != "" {
		name += "-" + user
	}
	return name
}
