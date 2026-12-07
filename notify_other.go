//go:build !linux && !darwin && !windows
// +build !linux,!darwin,!windows

package main

import "errors"

func showNotification(title, body string) error {
	return errors.New("desktop notifications are not supported on this platform")
}
