//go:build !windows
// +build !windows

package main

import "io"

// acquirePlatformGuard has no Unix counterpart: the PID file is enough to stop
// a previous instance, and there is no per-session kernel object to lean on.
func acquirePlatformGuard() (io.Closer, error) {
	return nil, nil
}
