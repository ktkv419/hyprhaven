package main

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// captureLog redirects the standard logger into the returned buffer for the
// duration of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	originalWriter := log.Writer()
	originalFlags := log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(originalWriter)
		log.SetFlags(originalFlags)
	})
	return &buf
}

func TestLoggingTransportLogsAndRedacts(t *testing.T) {
	logs := captureLog(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client := &http.Client{Transport: &loggingTransport{base: http.DefaultTransport}}
	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/v1/search?sorting=favorites&apikey=supersecret", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()

	out := logs.String()
	if strings.Contains(out, "supersecret") {
		t.Fatalf("log leaked the API key:\n%s", out)
	}
	if !strings.Contains(out, "request: GET ") {
		t.Fatalf("log is missing the request line:\n%s", out)
	}
	if !strings.Contains(out, "response: 200 OK") {
		t.Fatalf("log is missing the response line:\n%s", out)
	}

	var loggedURL string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "request: GET ") {
			loggedURL = strings.TrimPrefix(line, "request: GET ")
			break
		}
	}
	u, err := url.Parse(loggedURL)
	if err != nil {
		t.Fatalf("logged URL %q does not parse: %v", loggedURL, err)
	}
	if got := u.Query().Get("apikey"); got != "***" {
		t.Errorf("logged apikey = %q, want ***", got)
	}
	if got := u.Query().Get("sorting"); got != "favorites" {
		t.Errorf("logged sorting = %q, want favorites", got)
	}
}

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("dial tcp: no route to host")
}

func TestLoggingTransportLogsFailures(t *testing.T) {
	logs := captureLog(t)

	client := &http.Client{Transport: &loggingTransport{base: failingTransport{}}}
	req, err := http.NewRequest(http.MethodGet, "https://wallhaven.cc/api/v1/search", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if _, err := client.Do(req); err == nil {
		t.Fatal("expected the request to fail")
	}

	out := logs.String()
	for _, want := range []string{"request: GET ", "request failed", "no route to host"} {
		if !strings.Contains(out, want) {
			t.Errorf("log is missing %q:\n%s", want, out)
		}
	}
}
