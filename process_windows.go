//go:build windows
// +build windows

package main

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// processAlive reports whether pid exists and is still running. Access denied
// means the process exists but belongs to another user or was elevated.
func processAlive(pid int) (bool, error) {
	handle, _, err := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		if errno, isErrno := err.(syscall.Errno); isErrno && errno == syscall.ERROR_ACCESS_DENIED {
			return true, nil
		}
		return false, nil
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }()

	var code uint32
	ok, _, callErr := procGetExitCodeProcess.Call(handle, uintptr(unsafe.Pointer(&code)))
	if ok == 0 {
		return false, callErr
	}
	return code == stillActive, nil
}

// processImageName returns the full executable path of pid.
func processImageName(pid int) (string, error) {
	handle, _, err := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		if errno, isErrno := err.(syscall.Errno); isErrno && errno == syscall.ERROR_ACCESS_DENIED {
			return "", fmt.Errorf("%w: %v", errProcessInaccessible, err)
		}
		return "", err
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }()

	// QueryFullProcessImageNameW accepts long paths, so do not clamp this to
	// MAX_PATH.
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	ok, _, callErr := procQueryFullProcessImageNameW.Call(
		handle, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)),
	)
	if ok == 0 {
		return "", callErr
	}
	if size == 0 {
		return "", errors.New("empty executable path")
	}
	return syscall.UTF16ToString(buf[:size]), nil
}

func killProcess(pid int) error {
	handle, _, err := procOpenProcess.Call(processTerminate, 0, uintptr(pid))
	if handle == 0 {
		return fmt.Errorf("open process: %w", err)
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }()

	if ok, _, callErr := procTerminateProcess.Call(handle, 1); ok == 0 {
		return fmt.Errorf("terminate process: %w", callErr)
	}
	return nil
}
