//go:build windows
// +build windows

package main

import "syscall"

// Shared Win32 bindings for the console, process, single-instance, and
// notification helpers in this package. Keeping them in one file avoids
// duplicate lazy-DLL declarations across the Windows builds.
var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")

	procAttachConsole              = kernel32.NewProc("AttachConsole")
	procCreateMutexW               = kernel32.NewProc("CreateMutexW")
	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procGetExitCodeProcess         = kernel32.NewProc("GetExitCodeProcess")
	procTerminateProcess           = kernel32.NewProc("TerminateProcess")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procMessageBoxW                = user32.NewProc("MessageBoxW")
)

const (
	attachParentProcess = ^uint32(0) // 0xFFFFFFFF

	processQueryLimitedInformation = 0x1000
	processTerminate               = 0x0001
	stillActive                    = 259

	mbOK            = 0x00000000
	mbIconWarning   = 0x00000030
	mbSetForeground = 0x00010000
	mbTopMost       = 0x00040000
)
