package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestNormalizeProcessName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{`C:\Tools\HyprHaven.EXE`, "hyprhaven"},
		{`/usr/local/bin/hyprhaven`, "hyprhaven"},
		{"  hyprhaven.exe\n", "hyprhaven"},
		{"hyprhaven", "hyprhaven"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := normalizeProcessName(tt.in); got != tt.want {
			t.Errorf("normalizeProcessName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestWaitForExitTimesOutOnLiveProcess(t *testing.T) {
	if waitForExit(os.Getpid(), 150*time.Millisecond) {
		t.Fatal("waitForExit reported that our own live process exited")
	}
}

func TestWaitForExitDetectsExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX helper process")
	}
	cmd := exec.Command("true")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start helper process: %v", err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatalf("helper process: %v", err)
	}
	if !waitForExit(pid, time.Second) {
		t.Fatalf("waitForExit did not notice pid %d exiting", pid)
	}
}

func TestStopPreviousInstanceIgnoresGarbage(t *testing.T) {
	for _, content := range []string{"", "not-a-pid", "0", "-5", strconv.Itoa(os.Getpid())} {
		path := filepath.Join(t.TempDir(), "hyprhaven.pid")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write pid file: %v", err)
		}
		if err := stopPreviousInstance(path); err != nil {
			t.Errorf("stopPreviousInstance(%q) = %v, want nil", content, err)
		}
	}
}

func TestStopPreviousInstanceIgnoresStalePID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hyprhaven.pid")
	// A PID that is very unlikely to exist; the file is simply stale.
	if err := os.WriteFile(path, []byte("4194303\n"), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}
	alive, err := processAlive(4194303)
	if err != nil || alive {
		t.Skip("pid 4194303 exists on this machine")
	}
	if err := stopPreviousInstance(path); err != nil {
		t.Errorf("stopPreviousInstance(stale) = %v, want nil", err)
	}
}

func TestStopPreviousInstanceLeavesForeignProcessesAlone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX helper process")
	}
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start helper process: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})

	path := filepath.Join(t.TempDir(), "hyprhaven.pid")
	if err := os.WriteFile(path, []byte(strconv.Itoa(cmd.Process.Pid)+"\n"), 0o644); err != nil {
		t.Fatalf("write pid file: %v", err)
	}

	if err := stopPreviousInstance(path); err != nil {
		t.Fatalf("stopPreviousInstance = %v, want nil", err)
	}
	alive, err := processAlive(cmd.Process.Pid)
	if err != nil || !alive {
		t.Fatalf("stopPreviousInstance killed an unrelated process (alive=%t, err=%v)", alive, err)
	}
}

func TestIsHyprhavenProcessSelf(t *testing.T) {
	ours, err := isHyprhavenProcess(os.Getpid())
	if err != nil {
		t.Fatalf("isHyprhavenProcess(self) error: %v", err)
	}
	if !ours {
		t.Error("isHyprhavenProcess(self) = false, want true")
	}
}

func TestProcessAliveIgnoresZombies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("zombies are a POSIX concept")
	}
	if _, err := exec.LookPath("true"); err != nil {
		t.Skip("no `true` helper on this system")
	}

	cmd := exec.Command("true")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start helper process: %v", err)
	}
	pid := cmd.Process.Pid
	// Reap the zombie only at the end; until Wait runs the child stays visible.
	t.Cleanup(func() { _ = cmd.Wait() })

	deadline := time.Now().Add(5 * time.Second)
	for {
		alive, err := processAlive(pid)
		if err != nil {
			t.Fatalf("processAlive(%d): %v", pid, err)
		}
		if !alive {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid %d still reported alive; zombie not detected", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestInstanceLockReleaseRemovesPIDFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HYPRHAVEN_DATA_DIR", dir)

	lock, err := acquireInstanceLock()
	if err != nil {
		t.Fatalf("acquireInstanceLock: %v", err)
	}

	pidPath := filepath.Join(dir, "hyprhaven.pid")
	data, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	if got, want := string(data), strconv.Itoa(os.Getpid())+"\n"; got != want {
		t.Errorf("pid file = %q, want %q", got, want)
	}

	lock.Release()
	if _, err := os.Stat(pidPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("pid file still exists after Release: %v", err)
	}
}
