package main

import (
	"log"
	"net/http"
	"time"
)

// loggingTransport writes one line per outgoing request and one per response,
// including status, size, and duration. The wallhaven API key is redacted so
// the log file can be shared safely.
type loggingTransport struct {
	base http.RoundTripper
}

func (t *loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}

	rawURL := ""
	if req.URL != nil {
		rawURL = redactURL(req.URL.String())
	}
	log.Printf("request: %s %s", req.Method, rawURL)

	started := time.Now()
	resp, err := base.RoundTrip(req)
	elapsed := time.Since(started).Round(time.Millisecond)
	if err != nil {
		log.Printf("request failed after %s: %v", elapsed, err)
		return nil, err
	}

	size := "size unknown"
	if resp.ContentLength >= 0 {
		size = formatBytes(resp.ContentLength)
	}
	log.Printf("response: %s, %s, %s", resp.Status, size, elapsed)
	return resp, nil
}
