package main

import (
	"bytes"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRedactURL(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantSame bool
		wantKey  string
	}{
		{name: "no query", in: "https://wallhaven.cc/api/v1/search", wantSame: true},
		{name: "no api key", in: "https://wallhaven.cc/api/v1/search?sorting=favorites", wantSame: true},
		{name: "api key", in: "https://wallhaven.cc/api/v1/search?sorting=favorites&apikey=supersecret"},
		{name: "api key with following param", in: "https://wallhaven.cc/api/v1/search?apikey=supersecret&page=2"},
		{name: "invalid url", in: "https://wallhaven.cc/%zz", wantSame: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := redactURL(tt.in)
			if strings.Contains(got, "supersecret") {
				t.Fatalf("redactURL(%q) leaked the API key: %q", tt.in, got)
			}
			if tt.wantSame {
				if got != tt.in {
					t.Fatalf("redactURL(%q) = %q, want unchanged", tt.in, got)
				}
				return
			}

			u, err := url.Parse(got)
			if err != nil {
				t.Fatalf("redactURL(%q) returned an unparsable URL %q: %v", tt.in, got, err)
			}
			if key := u.Query().Get("apikey"); key != "***" {
				t.Fatalf("apikey = %q, want ***", key)
			}
			if !strings.Contains(got, "sorting=favorites") && strings.Contains(tt.in, "sorting=favorites") {
				t.Fatalf("redactURL(%q) dropped other parameters: %q", tt.in, got)
			}
			if strings.Contains(tt.in, "page=2") && !strings.Contains(got, "page=2") {
				t.Fatalf("redactURL(%q) dropped other parameters: %q", tt.in, got)
			}
		})
	}
}

func TestDescribeOptionsHidesAPIKey(t *testing.T) {
	opts := options{
		interval: 15 * time.Minute, pageLimit: 5, noRepeat: 5,
		sorting: "favorites", order: "desc", topRange: "1M",
		categories: "111", purity: "100", atLeast: "1920x1080",
		ratios: "landscape", apiKey: "supersecret", notify: true,
	}

	got := describeOptions(opts)
	if strings.Contains(got, "supersecret") {
		t.Fatalf("describeOptions leaked the API key: %q", got)
	}
	for _, want := range []string{"apikey=set", "interval=15m0s", "sorting=favorites", "notify=true"} {
		if !strings.Contains(got, want) {
			t.Errorf("describeOptions = %q, missing %q", got, want)
		}
	}

	opts.apiKey = ""
	if got := describeOptions(opts); !strings.Contains(got, "apikey=unset") {
		t.Errorf("describeOptions without key = %q, want apikey=unset", got)
	}
}

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{900, "900 B"},
		{1024, "1.0 KiB"},
		{1536, "1.5 KiB"},
		{1 << 20, "1.0 MiB"},
		{3 << 30, "3.0 GiB"},
	}
	for _, tt := range tests {
		if got := formatBytes(tt.in); got != tt.want {
			t.Errorf("formatBytes(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		in   string
		max  int
		want string
	}{
		{"short", 10, "short"},
		{"exactly10!", 10, "exactly10!"},
		{"abcdefghij", 5, "abcde..."},
		{"", 5, ""},
		{"ignored", 0, "ignored"},
	}
	for _, tt := range tests {
		if got := truncate(tt.in, tt.max); got != tt.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
		}
	}
}

type failWriter struct{}

func (failWriter) Write(p []byte) (int, error) {
	return 0, errors.New("no console")
}

func TestBestEffortWriterContinuesAfterFailure(t *testing.T) {
	var buf bytes.Buffer
	w := bestEffortWriter{failWriter{}, &buf}

	n, err := w.Write([]byte("line\n"))
	if n != len("line\n") {
		t.Errorf("Write returned %d, want %d", n, len("line\n"))
	}
	if err == nil {
		t.Error("Write returned nil error despite a failing destination")
	}
	if got := buf.String(); got != "line\n" {
		t.Errorf("second destination got %q, want %q", got, "line\n")
	}
}

func TestRotatingWriter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hyprhaven.log")

	w, err := openRotatingLog(path, 100)
	if err != nil {
		t.Fatalf("openRotatingLog: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })

	first := bytes.Repeat([]byte("a"), 60)
	second := bytes.Repeat([]byte("b"), 60)
	if _, err := w.Write(first); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := w.Write(second); err != nil {
		t.Fatalf("second write: %v", err)
	}

	if info, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("rotated file missing: %v", err)
	} else if info.Size() != int64(len(first)) {
		t.Errorf("rotated file size = %d, want %d", info.Size(), len(first))
	}

	current, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read current log: %v", err)
	}
	if !bytes.Equal(current, second) {
		t.Errorf("current log = %d bytes of %q, want the newest line only", len(current), string(current[:1]))
	}
}
