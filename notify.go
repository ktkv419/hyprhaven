package main

import (
	"log"
	"time"
)

// notifyCooldown keeps a broken network from turning the desktop into a stack
// of notifications when the daemon retries on every interval.
const notifyCooldown = 5 * time.Minute

// sendNotification is a variable so tests can observe calls without showing a
// real notification.
var sendNotification = showNotification

// notifier shows one desktop notification per failure streak, throttled by
// cooldown. A successful cycle clears the throttle so the next failure is
// reported immediately.
type notifier struct {
	enabled  bool
	cooldown time.Duration
	last     time.Time
}

func newNotifier(enabled bool) *notifier {
	return &notifier{enabled: enabled, cooldown: notifyCooldown}
}

// allow reports whether a notification may be sent at now and records the
// attempt when it returns true.
func (n *notifier) allow(now time.Time) bool {
	if n == nil || !n.enabled {
		return false
	}
	if !n.last.IsZero() && now.Sub(n.last) < n.cooldown {
		return false
	}
	n.last = now
	return true
}

func (n *notifier) success() {
	if n == nil {
		return
	}
	n.last = time.Time{}
}

func (n *notifier) failure(err error) {
	if err == nil || !n.allow(time.Now()) {
		return
	}
	body := truncate(err.Error(), 400)
	log.Printf("showing failure notification")
	if err := sendNotification("Hyprhaven: wallpaper update failed", body); err != nil {
		log.Printf("warning: notification failed: %v", err)
	}
}
