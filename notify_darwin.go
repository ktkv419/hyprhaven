//go:build darwin
// +build darwin

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

func showNotification(title, body string) error {
	script := fmt.Sprintf(
		`display notification "%s" with title "%s"`,
		appleScriptString(body), appleScriptString(title),
	)
	if err := exec.Command("osascript", "-e", script).Run(); err != nil {
		return fmt.Errorf("osascript: %w", err)
	}
	return nil
}

func appleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}
