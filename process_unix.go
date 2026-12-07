//go:build !windows
// +build !windows

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// processAlive reports whether pid exists and can still run. EPERM means the
// process belongs to another user. A zombie (a killed child whose shell has
// not reaped it yet) is reported as not alive: kill(2) still succeeds for it,
// but nothing is running any more.
func processAlive(pid int) (bool, error) {
	err := syscall.Kill(pid, 0)
	switch {
	case err == nil:
		return !processIsZombie(pid), nil
	case errors.Is(err, syscall.ESRCH):
		return false, nil
	case errors.Is(err, syscall.EPERM):
		return true, nil
	default:
		return false, err
	}
}

func processIsZombie(pid int) bool {
	if data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		// Field 3 is the state; the command name in field 2 may contain
		// spaces and parentheses, so parse from the last ')'.
		if i := bytes.LastIndexByte(data, ')'); i >= 0 && i+2 < len(data) {
			state := data[i+2]
			return state == 'Z' || state == 'X'
		}
		return false
	}

	// No /proc (macOS): ask ps. A zombie is reported with state "Z".
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "stat=").Output()
	if err != nil {
		return false
	}
	state := strings.TrimSpace(string(out))
	return strings.HasPrefix(state, "Z") || strings.HasPrefix(state, "X")
}

// processImageName returns the executable path or name of pid. ps is used
// instead of /proc so the same code works on Linux and macOS.
func processImageName(pid int) (string, error) {
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(string(out))
	if name == "" {
		return "", errors.New("empty process name")
	}
	return name, nil
}

func killProcess(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Kill()
}
