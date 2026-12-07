//go:build linux
// +build linux

package main

import (
	"fmt"
	"os/exec"
)

// sendNotification shows a desktop notification with notify-send. Headless
// sessions and desktops without libnotify return an error, which the caller
// logs and ignores.
func showNotification(title, body string) error {
	if _, err := exec.LookPath("notify-send"); err != nil {
		return fmt.Errorf("notify-send not found: %w", err)
	}
	return exec.Command("notify-send", "--app-name=hyprhaven", "--urgency=normal", title, body).Run()
}
