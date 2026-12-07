//go:build linux
// +build linux

package wallpaper

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// fallbackModes maps a scaling mode to the matching feh background flag. The
// swaybg backend accepts the mode names directly.
var fallbackModes = map[string]string{
	"stretch": "--bg-scale",
	"fill":    "--bg-fill",
	"fit":     "--bg-max",
	"center":  "--bg-center",
	"tile":    "--bg-tile",
}

// fallbackMode returns the scaling mode for the swaybg/feh backends. It can be
// overridden with HYPRHAVEN_MODE. The default, fill, keeps the image's aspect
// ratio and crops the overflow instead of stretching it.
func fallbackMode() (string, error) {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("HYPRHAVEN_MODE")))
	if mode == "" {
		return "fill", nil
	}
	if _, ok := fallbackModes[mode]; !ok {
		return "", fmt.Errorf("invalid HYPRHAVEN_MODE %q (want stretch, fill, fit, center, or tile)", mode)
	}
	return mode, nil
}

// setFallback sets the wallpaper with swaybg, falling back to feh when swaybg
// is not available.
func setFallback(file string) error {
	mode, err := fallbackMode()
	if err != nil {
		return err
	}
	if err := startSwaybg(file, mode); err == nil {
		return nil
	}
	return exec.Command("feh", fallbackModes[mode], file).Run()
}

func startSwaybg(file, mode string) error {
	// Older versions started a new swaybg on every cycle without stopping the
	// previous one. Stop any instance showing a hyprhaven wallpaper first so
	// the processes do not accumulate.
	stopSwaybg(filepath.Dir(file))

	cmd := exec.Command("swaybg", "-i", file, "-m", mode)
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reap the child when it exits. It is intentionally detached from the
	// hyprhaven process lifetime so it survives daemon restarts.
	go func() { _ = cmd.Wait() }()
	return nil
}

// stopSwaybg terminates swaybg instances that display a wallpaper managed by
// hyprhaven. The image path is used as the marker because it is the only way
// to match instances started by older versions, which did not record a PID.
func stopSwaybg(wallpaperDir string) {
	for _, pid := range swaybgPIDs(wallpaperDir) {
		process, err := os.FindProcess(pid)
		if err != nil {
			continue
		}
		_ = process.Signal(syscall.SIGTERM)
	}
}

// swaybgPIDs returns the PIDs of swaybg processes whose image lives in
// wallpaperDir.
func swaybgPIDs(wallpaperDir string) []int {
	prefix := strings.TrimSuffix(wallpaperDir, string(os.PathSeparator)) + string(os.PathSeparator)
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}

	var pids []int
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if err != nil {
			continue
		}
		args := strings.Split(string(cmdline), "\x00")
		if len(args) == 0 || filepath.Base(args[0]) != "swaybg" {
			continue
		}
		for _, arg := range args[1:] {
			if strings.HasPrefix(arg, prefix) {
				pids = append(pids, pid)
				break
			}
		}
	}
	return pids
}
