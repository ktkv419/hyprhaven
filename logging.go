package main

import (
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sync"
)

const (
	logFileName = "hyprhaven.log"
	maxLogBytes = 1 << 20 // 1 MiB, rotated to hyprhaven.log.1
)

// logWriter receives usage text and, once setupLogging runs, all log lines.
// main installs the console/file fan-out before flags are parsed so that -h
// output is visible on every platform, including the Windows GUI build.
var logWriter io.Writer = os.Stderr

// setupLogging sends log output to stderr, to the console that launched the
// process (Windows GUI builds have none of their own), and to a rotating file
// in the data directory. The file is the only trace left by a Windows release
// build that was started from Explorer.
func setupLogging() {
	writers := []io.Writer{os.Stderr}
	if console, err := attachParentConsole(); err == nil && console != nil {
		writers = append(writers, console)
	}

	if dir, err := dataDir(); err == nil {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			if file, err := openRotatingLog(filepath.Join(dir, logFileName), maxLogBytes); err == nil {
				writers = append(writers, file)
			}
		}
	}

	logWriter = bestEffortWriter(writers)
	log.SetOutput(logWriter)
}

// bestEffortWriter fans a log line out to every destination even if one of
// them fails. io.MultiWriter stops at the first error, which would drop every
// line in a detached Windows build before it reached the log file.
type bestEffortWriter []io.Writer

func (w bestEffortWriter) Write(p []byte) (int, error) {
	var firstErr error
	for _, dst := range w {
		if _, err := dst.Write(p); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return len(p), firstErr
}

// rotatingWriter appends to a file and renames it to path+".1" once it grows
// past max, keeping one previous generation around.
type rotatingWriter struct {
	path string
	max  int64

	mu   sync.Mutex
	file *os.File
	size int64
}

func openRotatingLog(path string, max int64) (*rotatingWriter, error) {
	w := &rotatingWriter{path: path, max: max}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *rotatingWriter) open() error {
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	w.file = file
	w.size = info.Size()
	return nil
}

func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	if w.size+int64(len(p)) > w.max {
		w.rotate()
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

// rotate must be called with the lock held.
func (w *rotatingWriter) rotate() {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	_ = os.Remove(w.path + ".1")
	_ = os.Rename(w.path, w.path+".1")
	_ = w.open()
}

// Close releases the file handle. Windows cannot delete an open file, so tests
// and anything that rotates the log directory need this.
func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// redactURL hides the wallhaven API key so it never reaches the log file.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	q := u.Query()
	if _, ok := q["apikey"]; !ok {
		return raw
	}
	q.Set("apikey", "***")
	u.RawQuery = q.Encode()
	return u.String()
}

// describeOptions renders the effective settings for the startup log line.
// The API key is reported as set/unset and never printed.
func describeOptions(o options) string {
	apiKey := "unset"
	if o.apiKey != "" {
		apiKey = "set"
	}
	return fmt.Sprintf(
		"interval=%s pageLimit=%d page=%d norepeat=%d sorting=%s order=%s topRange=%s categories=%s purity=%s atLeast=%q resolutions=%q ratios=%q colors=%q seed=%q ids=%q once=%t notify=%t apikey=%s",
		o.interval, o.pageLimit, o.page, o.noRepeat, o.sorting, o.order,
		o.topRange, o.categories, o.purity, o.atLeast, o.resolutions,
		o.ratios, o.colors, o.seed, o.ids, o.once, o.notify, apiKey,
	)
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// truncate shortens free-form text for desktop notifications, which are easy
// to lose if they are longer than a couple of lines.
func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
