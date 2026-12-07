//go:build windows
// +build windows

package main

import (
	"io"
	"os"
	"syscall"
)

// attachParentConsole reconnects output to the console that launched the
// process. Release builds use the GUI subsystem (-H windowsgui), so os.Stderr
// is not connected to anything and without this every message, including -h
// output, would be invisible when the binary is started from cmd/PowerShell.
func attachParentConsole() (io.Writer, error) {
	ok, _, err := procAttachConsole.Call(uintptr(attachParentProcess))
	if ok == 0 {
		if errno, isErrno := err.(syscall.Errno); isErrno && errno == syscall.ERROR_ACCESS_DENIED {
			// A console is already attached (console-subsystem build or
			// started from a terminal), so stderr works as usual.
			return nil, nil
		}
		return nil, err
	}

	out, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return nil, err
	}
	return out, nil
}
