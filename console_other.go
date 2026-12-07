//go:build !windows
// +build !windows

package main

import "io"

// attachParentConsole is a no-op outside Windows: console-subsystem binaries
// already write to the terminal that started them.
func attachParentConsole() (io.Writer, error) {
	return nil, nil
}
