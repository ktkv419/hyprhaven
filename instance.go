package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var (
	// errInstanceRunning means another hyprhaven process is alive and could not
	// be stopped. Starting a second daemon would make both processes fight over
	// the PID file, the history, and the downloaded wallpapers, so the new one
	// exits instead.
	errInstanceRunning = errors.New("another hyprhaven instance is already running")

	// errInstanceHeld is reported by the platform guard when the OS already
	// owns the single-instance object.
	errInstanceHeld = errors.New("single-instance guard is already held")

	// errProcessInaccessible means a live PID in the PID file exists but cannot
	// be inspected, typically because it was started with higher privileges.
	errProcessInaccessible = errors.New("process cannot be inspected")
)

const (
	killWait  = 3 * time.Second
	killPoll  = 50 * time.Millisecond
	guardWait = 2 * time.Second
	guardPoll = 50 * time.Millisecond
)

// instanceLock makes sure only one hyprhaven process runs at a time. When a
// new instance starts, it verifies and terminates the previous one recorded in
// the PID file, then takes the platform guard (a named mutex on Windows) so two
// processes started at the same moment cannot both proceed.
type instanceLock struct {
	path  string
	pid   int
	guard io.Closer
}

func acquireInstanceLock() (*instanceLock, error) {
	dir, err := dataDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	path := filepath.Join(dir, "hyprhaven.pid")
	if err := stopPreviousInstance(path); err != nil {
		return nil, err
	}

	guard, err := acquireGuard()
	if err != nil {
		if errors.Is(err, errInstanceHeld) {
			return nil, fmt.Errorf("%w: stop the other process or run with the same privileges", errInstanceRunning)
		}
		return nil, fmt.Errorf("acquire single-instance guard: %w", err)
	}

	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		if guard != nil {
			_ = guard.Close()
		}
		return nil, fmt.Errorf("write PID file: %w", err)
	}
	return &instanceLock{path: path, pid: os.Getpid(), guard: guard}, nil
}

// acquireGuard retries briefly: a terminated previous instance can take a
// moment to release its named mutex, and reporting "already running" for a
// process that is exiting would leave the machine with no daemon at all.
func acquireGuard() (io.Closer, error) {
	deadline := time.Now().Add(guardWait)
	for {
		guard, err := acquirePlatformGuard()
		if err == nil {
			return guard, nil
		}
		if !errors.Is(err, errInstanceHeld) || time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(guardPoll)
	}
}

// stopPreviousInstance terminates the process recorded in the PID file. A
// stale file is ignored, and a PID that belongs to an unrelated program is
// never killed.
func stopPreviousInstance(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil // nothing recorded
	}

	oldPID, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || oldPID <= 0 || oldPID == os.Getpid() {
		return nil
	}

	alive, err := processAlive(oldPID)
	if err != nil {
		log.Printf("warning: cannot check pid %d (%v); ignoring the pid file", oldPID, err)
		return nil
	}
	if !alive {
		log.Printf("ignoring stale pid file (pid %d is not running)", oldPID)
		return nil
	}
	ours, err := isHyprhavenProcess(oldPID)
	if err != nil {
		return fmt.Errorf("%w: pid %d is running but cannot be inspected (%v); stop it from Task Manager or grant the same administrator rights", errInstanceRunning, oldPID, err)
	}
	if !ours {
		log.Printf("pid file points at pid %d, which is not hyprhaven; leaving it alone", oldPID)
		return nil
	}

	log.Printf("stopping previous instance (pid %d)", oldPID)
	if err := killProcess(oldPID); err != nil {
		return fmt.Errorf("%w: could not stop pid %d: %v; run as the same user or with administrator rights", errInstanceRunning, oldPID, err)
	}
	// The kill was accepted, so the process is going away. If it is still
	// visible (a zombie its shell has not reaped, or a slow Windows teardown)
	// do not abort: that would leave no hyprhaven running at all.
	if waitForExit(oldPID, killWait) {
		log.Printf("previous instance stopped")
	} else {
		log.Printf("warning: pid %d is still visible after %s, continuing", oldPID, killWait)
	}
	return nil
}

// isHyprhavenProcess guards against PID reuse: the PID file may name a process
// that was started long after the daemon died.
func isHyprhavenProcess(pid int) (bool, error) {
	name, err := processImageName(pid)
	if err != nil {
		if errors.Is(err, errProcessInaccessible) {
			return false, err
		}
		log.Printf("warning: cannot inspect pid %d (%v); ignoring the pid file", pid, err)
		return false, nil
	}

	self, err := os.Executable()
	if err != nil {
		self = "hyprhaven"
	}
	want := normalizeProcessName(filepath.Base(self))
	got := normalizeProcessName(name)
	return got == want || got == "hyprhaven", nil
}

func normalizeProcessName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.TrimSuffix(name, ".exe")
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func waitForExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		alive, err := processAlive(pid)
		if err != nil || !alive {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(killPoll)
	}
}

func (l *instanceLock) Release() {
	if l.guard != nil {
		_ = l.guard.Close()
	}
	data, err := os.ReadFile(l.path)
	if err != nil {
		return
	}
	if strings.TrimSpace(string(data)) == strconv.Itoa(l.pid) {
		_ = os.Remove(l.path)
	}
}
