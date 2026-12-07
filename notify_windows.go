//go:build windows
// +build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// sendNotification shows a message box. A real toast would need a registered
// AppUserModelID and the WinRT notification API; a message box works on every
// Windows version without extra dependencies. It runs in its own goroutine so
// the daemon keeps retrying while the box is open.
func showNotification(title, body string) error {
	caption, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return err
	}
	text, err := syscall.UTF16PtrFromString(body)
	if err != nil {
		return err
	}

	go func() {
		_, _, _ = procMessageBoxW.Call(
			0,
			uintptr(unsafe.Pointer(text)),
			uintptr(unsafe.Pointer(caption)),
			uintptr(mbOK|mbIconWarning|mbSetForeground|mbTopMost),
		)
		runtime.KeepAlive(text)
		runtime.KeepAlive(caption)
	}()
	return nil
}
