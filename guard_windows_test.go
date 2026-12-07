//go:build windows
// +build windows

package main

import (
	"errors"
	"testing"
)

func TestMutexNameIsUserScoped(t *testing.T) {
	t.Setenv("USERNAME", `DOMAIN\alice`)

	got := mutexName()
	want := `Local\hyprhaven-single-instance-DOMAIN_alice`
	if got != want {
		t.Errorf("mutexName() = %q, want %q", got, want)
	}
}

func TestAcquirePlatformGuardIsExclusive(t *testing.T) {
	first, err := acquirePlatformGuard()
	if errors.Is(err, errInstanceHeld) {
		t.Skip("another hyprhaven instance is running")
	}
	if err != nil {
		t.Fatalf("first acquirePlatformGuard: %v", err)
	}
	defer func() { _ = first.Close() }()

	if _, err := acquirePlatformGuard(); !errors.Is(err, errInstanceHeld) {
		t.Fatalf("second acquirePlatformGuard = %v, want errInstanceHeld", err)
	}
}
