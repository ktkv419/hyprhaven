package main

import (
	"errors"
	"testing"
	"time"
)

func TestNotifierAllow(t *testing.T) {
	now := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)

	disabled := newNotifier(false)
	if disabled.allow(now) {
		t.Error("disabled notifier allowed a notification")
	}

	n := newNotifier(true)
	if !n.allow(now) {
		t.Fatal("first notification was not allowed")
	}
	if n.allow(now.Add(time.Minute)) {
		t.Error("notification allowed inside the cooldown")
	}
	if n.allow(now.Add(notifyCooldown - time.Second)) {
		t.Error("notification allowed before the cooldown expired")
	}
	if !n.allow(now.Add(notifyCooldown)) {
		t.Error("notification not allowed after the cooldown")
	}

	n.success()
	if !n.allow(now.Add(2 * notifyCooldown)) {
		t.Error("successful cycle did not reset the cooldown")
	}
}

func TestNotifierFailureIgnoresNil(t *testing.T) {
	n := newNotifier(true)
	n.failure(nil)
	if !n.last.IsZero() {
		t.Error("nil error should not consume the notification slot")
	}
}

func TestNotifierCooldownIsBounded(t *testing.T) {
	if notifyCooldown <= 0 {
		t.Fatal("notifyCooldown must be positive")
	}
	if n := newNotifier(true); n.cooldown != notifyCooldown {
		t.Errorf("cooldown = %s, want %s", n.cooldown, notifyCooldown)
	}
}

func TestNotifierFailureCallsSend(t *testing.T) {
	original := sendNotification
	t.Cleanup(func() { sendNotification = original })

	var gotTitle, gotBody string
	sendNotification = func(title, body string) error {
		gotTitle, gotBody = title, body
		return nil
	}

	n := newNotifier(true)
	err := errors.New("fetch wallpaper: request wallhaven: dial tcp: no route to host")
	n.failure(err)

	if gotTitle == "" || gotBody == "" {
		t.Fatalf("sendNotification not called (title=%q body=%q)", gotTitle, gotBody)
	}
	if gotBody != err.Error() {
		t.Errorf("body = %q, want %q", gotBody, err.Error())
	}
}
