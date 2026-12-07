# AGENTS.md

Guidance for AI coding agents working on Hyprhaven.

## Project

Hyprhaven is a small Go daemon that fetches a random wallpaper from [wallhaven.cc](https://wallhaven.cc/), downloads it, and applies it to the desktop. It rotates the wallpaper on an interval and runs on Windows, macOS, and Linux.

- Module: `ktkv419/hyprhaven`
- Go: 1.23+
- External dependency: `golang.org/x/sys` only (Windows registry)
- Wallpaper backends: first-party `internal/wallpaper` (no external wallpaper module)

## Where to work

The Go module root is this directory (the one containing `go.mod`). Run all Go commands here. The parent workspace may also contain a separate `wallpaper/` clone; it is legacy and is not referenced by this module.

## Layout

| Path                                    | Responsibility                                              |
| --------------------------------------- | ----------------------------------------------------------- |
| `main.go`                               | Flags, config, signal handling, run loop, `cycle`           |
| `wallhaven.go`                          | Wallhaven API client, search/ID lookup, pagination, parsing |
| `wallpaper.go`                          | Download, persistent storage, apply, cleanup, data dirs     |
| `history.go`                            | Persistent no-repeat wallpaper ID history                   |
| `instance.go`                           | Cross-platform PID-file single-instance lock                |
| `logging.go`                            | Log fan-out (console + rotating file), URL redaction        |
| `transport.go`                          | HTTP round-tripper that logs requests and responses         |
| `notify.go` + `notify_<os>.go`          | Failure notifications, throttled per failure streak         |
| `console_windows.go` + `console_other.go` | Windows console attach for the `-H windowsgui` build      |
| `process_<os>.go`                       | Process liveness/image name/terminate helpers               |
| `guard_windows.go` + `guard_other.go`   | Named-mutex single-instance guard on Windows                |
| `platform.go`                           | Platform details for the startup log line                   |
| `wallhaven_test.go`                     | Table-driven unit tests for pure logic                      |
| `logging_test.go`                       | Log writer, redaction, settings formatting tests            |
| `transport_test.go`                     | Request/response logging and key redaction tests            |
| `notify_test.go`                        | Notification throttle tests                                 |
| `instance_test.go`                      | PID-file and process-guard tests                            |
| `internal/wallpaper/`                   | Platform wallpaper setters; public API is `SetFromFile`     |
| `internal/wallpaper/darwin.go`          | macOS: `NSWorkspace` via AppleScriptObjC                    |
| `internal/wallpaper/windows.go`         | Windows: `SystemParametersInfoW` + lock-screen registry     |
| `internal/wallpaper/linux.go` + helpers | Linux: GNOME/KDE/XFCE/LXDE/Cinnamon/MATE/Deepin/swaybg/feh  |
| `Makefile`                              | Build/test/format/cross-compile targets                     |
| `README.md`                             | User-facing install and flag documentation                  |
| `.github/workflows/ci.yml`              | CI on push/PR; tagged releases via GoReleaser               |
| `.goreleaser.yaml`                      | Release targets, archives, checksums, changelog             |

## Commands

```bash
# Build for the host
make build                 # or: go build -o hyprhaven .

# Test / vet / format
make test                  # go test ./...
go vet ./...
make fmt                   # go fmt ./...

# Run one cycle (safe for testing)
./hyprhaven -once

# Run the daemon
./hyprhaven -t 15

# Cross-compile
GOOS=windows GOARCH=amd64 go build -o /tmp/hyprhaven.exe .
GOOS=linux   GOARCH=amd64 go build -o /tmp/hyprhaven .
GOOS=darwin  GOARCH=arm64 go build -o /tmp/hyprhaven .
```

Makefile targets: `build`, `build-darwin` (host arch), `build-darwin-arm64`, `build-darwin-amd64`, `build-linux`, `build-windows` (tray, `-H windowsgui`), `build-windows-debug` (console), `test`, `fmt`, `clean`, `install`, `doc`. `build-windows-dev` is WSL-specific.

## Architecture

1. `main.go` parses flags, creates a `signal.NotifyContext` for `SIGINT`/`SIGTERM`, acquires the PID lock, and loops over `cycle`.
2. `main.go` loads the no-repeat history, logs a startup banner (version, OS/arch, data dir, log path, effective flags with a redacted API key, platform details), then `cycle` asks the client for one `wallpaperInfo` (skipping recent IDs), downloads it with the shared HTTP client, calls `applyWallpaper` (which wraps `wallpaper.SetFromFile`), removes older downloaded files, and records the ID only after the apply succeeds.
3. `cycle` logs the selected wallpaper, the stored file, and the download/apply/cycle durations. A failed cycle is logged and triggers `notifier.failure`, which is throttled to one desktop notification per five minutes; a successful cycle resets that throttle.
4. `logging.go` fans log output out to stderr, the parent console (Windows GUI builds), and `<dataDir>/hyprhaven.log` (1 MiB, rotated to `.1`). `bestEffortWriter` keeps writing to the file even when the console handle is invalid.
5. `transport.go` wraps `http.DefaultTransport`, logging every request URL (API key replaced with `***`), the status, size, and duration.
6. `instance.go` reads the PID file, checks that the PID is still alive and is actually hyprhaven (guarding against PID reuse), kills it, waits for it to exit, then takes a platform guard (named mutex on Windows) before writing its own PID.
7. `wallhaven.go`:
    - Search: fetch page 1 for metadata; use `-page` when set, otherwise choose a random page in `[1, min(meta.last_page, -pq)]`; pick a random item from that page that is not in the no-repeat window.
    - IDs: pick a random ID from `-id` that is not in the no-repeat window and fetch `/w/{id}`.
    - All search API parameters are exposed as flags and validated by `normalize*` helpers (`q`, `categories`, `purity`, `sorting`, `order`, `topRange`, `atleast`, `resolutions`, `ratios`, `colors`, `page`, `seed`, `apikey`).
8. `wallpaper.go` owns the HTTP download (2-minute timeout, 100 MiB cap), atomic storage, persistent data directory, and cleanup.
9. `history.go` keeps the last N applied wallpaper IDs in `<dataDir>/history.json`, loaded at startup and saved atomically after each successful apply.
10. `instance.go` writes `<dataDir>/hyprhaven.pid`; on startup it stops the previous PID if it is still alive and refuses to start when that process cannot be stopped.

## Rules

- Prefer the standard library. Do not add dependencies unless necessary; the only external module is `golang.org/x/sys`.
- Never reintroduce `github.com/ktkv419/wallpaper`, a `replace` directive, or a separate wallpaper module. The source of truth is `internal/wallpaper`.
- Keep `internal/wallpaper` minimal: it intentionally exposes only `SetFromFile`. Add `Get`/`SetMode`/`SetFromURL` only if a feature actually needs them.
- Return errors from fetch/download/apply paths and wrap them with `%w`. Do not call `log.Fatalf` there; the loop is designed to log and retry.
- Use `context.Context` for all HTTP requests and the shared `*http.Client` from `newHTTPClient`.
- Use `math/rand/v2` (`rand.IntN`), not the legacy global `math/rand`.
- Use `any` instead of `interface{}` in new code.
- Keep the run loop interruptible with `select` on `ctx.Done()` and `time.After`; do not use `time.Sleep`.
- Log with the standard `log` package (the `hyprhaven:` prefix is set in `main`). Never log `-apikey`; use `redactURL` for request URLs and `describeOptions` for the settings line.
- Add table-driven tests for pure logic in `wallhaven_test.go`. Tests for logging, redaction, notifications, and the instance lock live in `logging_test.go`, `transport_test.go`, `notify_test.go`, and `instance_test.go`.
- Keep the log useful on its own: a report should be diagnosable from `<dataDir>/hyprhaven.log` without asking for more context (version, platform, settings, requests, timings).

## Platform notes

### macOS

- `internal/wallpaper/darwin.go` uses `NSWorkspace` through `osascript`/AppleScriptObjC. This is deliberate: the old `System Events`/`Finder` `set picture` AppleScript is broken on macOS 15 (it rewrites the wallpaper store to a relative path and falls back to the system wallpaper). Do not revert it.
- The `NSWorkspace` path does not require Automation/TCC permission.
- Verify changes with `./hyprhaven -once` and confirm the desktop actually changed. `NSWorkspace`'s current URL should point at the downloaded file; the old Finder/System Events query may return `missing value`.

### Windows

- `internal/wallpaper/windows.go` sets the desktop via `SystemParametersInfoW` and mirrors it to the lock screen via registry keys.
- Lock-screen mirroring is optional: without Administrator rights the HKLM keys cannot be written, so `SetFromFile` logs `lock screen not updated: ...` and still updates the desktop. Do not reintroduce the old `runAsAdmin` relaunch; it spawned a duplicate daemon on every rotation and those copies could not always be killed by the next launch.
- `SetFromFile` always returns in the same process. Do not add code that calls `os.Exit` from the wallpaper backend.
- `make build-windows` uses `-H windowsgui` for a tray/no-console build; use `make build-windows-debug` for a console build.
- The GUI build has no console of its own. `console_windows.go` attaches to the parent console (`AttachConsole(ATTACH_PARENT_PROCESS)` + `CONOUT$`) so `hyprhaven.exe -h` and log lines show up in `cmd`/PowerShell, and `logging.go` always writes `<dataDir>/hyprhaven.log` for the Explorer/startup case.
- The release binary has no console of its own, so never rely on a console for error reporting. Anything that fails must also be in the log file.
- Single-instance relies on the PID file plus `Local\hyprhaven-single-instance` (`guard_windows.go`). A failed kill is fatal: do not fall back to "start anyway", which is what allowed duplicate daemons.

### Linux

- `internal/wallpaper/linux.go` dispatches on `XDG_CURRENT_DESKTOP` and shells out to `gsettings`, `qdbus`, `dconf`, `xfconf-query`, `pcmanfm`, `swaybg`, or `feh`.
- The fallback path is `swaybg`, then `feh`, and applies to desktops without a dedicated case, including Hyprland. It scales the image using `HYPRHAVEN_MODE` (default `fill`: keep the aspect ratio and crop the overflow; also `stretch`, `fit`, `center`, `tile`).
- Every fallback apply stops earlier `swaybg` instances whose image lives in the wallpaper directory before starting a new one. Do not remove this: older versions leaked one process per cycle.

## CLI flags

Defaults and help text live in `parseFlags` (`main.go`) and the README. Keep them in sync.

| Flag      | Default     | Meaning                                   |
| --------- | ----------- | ----------------------------------------- |
| `-t`      | `15`        | Minutes between changes                   |
| `-pq`     | `5`         | Maximum random search page                |
| `-page`   | `0`         | Exact search page, `0` = random           |
| `-norepeat` | `5`       | Recent wallpaper IDs to skip, `0` = off   |
| `-s`      | `favorites` | Sorting                                   |
| `-o`      | `desc`      | Sorting order                             |
| `-tr`     | `1M`        | Toplist range (with `-s toplist`)         |
| `-c`      | `111`       | Categories (mask or names)                |
| `-q`      | `""`        | Search query                              |
| `-p`      | `100`       | Purity (mask or names)                    |
| `-apikey` | `""`        | Wallhaven API key                         |
| `-sz`     | `1920x1080` | Minimum resolution                        |
| `-res`    | `""`        | Exact resolutions, comma-separated        |
| `-r`      | `landscape` | Ratio(s)                                  |
| `-color`  | `""`        | Palette colors, comma-separated hex       |
| `-seed`   | `""`        | Random seed (requires `-s random`)        |
| `-id`     | `""`        | Comma-separated wallpaper IDs             |
| `-once`   | `false`     | Set one wallpaper and exit                |
| `-notify` | `true`      | Desktop notification on a failed update   |

## Data and state

- Wallpapers: `<dataDir>/wallpapers/wallhaven-<id>-<unixnano>.<ext>`
- History: `<dataDir>/history.json` (`{"ids":["..."]}`, newest last)
- PID file: `<dataDir>/hyprhaven.pid`
- Log: `<dataDir>/hyprhaven.log` (+ `hyprhaven.log.1` after rotation, 1 MiB each)
- `<dataDir>`:
    - macOS: `~/Library/Application Support/hyprhaven`
    - Windows: `%LocalAppData%\hyprhaven`
    - Linux: `$XDG_DATA_HOME/hyprhaven` or `~/.local/share/hyprhaven`
- Override with `HYPRHAVEN_DATA_DIR`.
- After a successful apply, only the current wallpaper file is kept; older `wallhaven-*` and `.download-*` files are removed.

## Pitfalls

- Use `meta.last_page` for pagination. Do not compute pages as `total/per_page + 1`.
- Check `len(data) > 0` before indexing; the last page can be short and empty searches exist.
- `-pq` is an upper bound on the random page, not the page to fetch. `-page` overrides it with an exact page.
- Without `-apikey`, `sanitizePurity` clears the NSFW bit (last digit) of the purity mask. The API key query parameter is `apikey`, not `wh_api`.
- `searchParams.values` only sends `topRange` for `-s toplist` and `seed` for `-s random`. Random sorting returns `meta.seed` on page 1, which `pickRandom` reuses on the chosen page so the shuffle is stable.
- Validate search filters through the `normalize*` helpers before requesting. The API silently ignores bad `purity`/`sorting`/`order` values, returns a 500 for malformed `categories`, and only accepts the documented color palette.
- The API ignores `resolutions` when `atleast` is also sent, so `searchParams.values` sends one or the other and `-res` takes precedence over `-sz`.
- Record a wallpaper ID in the history only after `SetFromFile` succeeds; a failed download or apply must not consume a window slot.
- History is a rolling window: `trimIDs` keeps the newest N unique IDs, and `-norepeat 0` disables both reading and writing. A corrupt `history.json` returns an error with an empty tracker so the daemon warns and continues.
- `pickRandom` checks up to `maxPageAttempts` pages for an unused ID. If the whole pool is inside the window (e.g. an `-id` list smaller than `-norepeat`), it returns `errAllUsed` rather than repeating.
- Downloads use unique filenames so a failed rename cannot delete the currently displayed wallpaper.
- Run `cleanupWallpapers` only after `SetFromFile` succeeds.
- The PID lock verifies the target process name before killing it (PID reuse would otherwise kill an unrelated program) and waits for it to exit. A live but uninspectable PID (usually an elevated older build) is fatal with an actionable message. Do not replace it with a process-name scan.
- A PID that cannot be stopped is fatal (`errInstanceRunning`); running two daemons corrupts the shared PID file, history, and wallpaper directory. After a *successful* kill, a still-visible PID is only a warning: it is a zombie waiting to be reaped, and aborting there left the machine with no daemon at all.
- `processAlive` must treat zombies as dead (`/proc/<pid>/stat` state `Z`/`X`, `ps -o stat=` on macOS). A killed daemon that its shell has not reaped still answers `kill(pid, 0)`.
- `acquireGuard` retries for up to two seconds because a terminated previous instance can take a moment to release the Windows named mutex.
- `bestEffortWriter` must stay: `io.MultiWriter` stops at the first failing destination, and the invalid stderr handle of a detached Windows GUI build would otherwise drop every line before it reached the log file.
- `redactURL` must wrap every logged request URL. `-apikey` is never printed, including in `describeOptions`.
- `notifier.failure` is throttled by `notifyCooldown` and reset by `notifier.success`; do not notify on every cycle.
- On Windows, `sendNotification` shows a message box from a goroutine so the run loop keeps retrying; do not call it synchronously.
- The sibling `../wallpaper/` directory is a legacy separate clone; do not import from it.

## Before finishing

- `gofmt -w` changed files (or `make fmt`)
- `go vet ./...` (also `GOOS=windows go vet ./...` and `GOOS=darwin go vet ./...`)
- `go test ./...` (or `go test -race ./...`)
- `go build ./...`
- If you touched `internal/wallpaper`, cross-compile Windows, Linux, and macOS.
- If you touched the macOS backend, run `./hyprhaven -once` and confirm the wallpaper actually changes.
- If you touched logging, run `./hyprhaven -h` and `./hyprhaven -once`, then check `<dataDir>/hyprhaven.log` for the help text, the settings line, and redacted request URLs.
- Update `README.md` when flags, defaults, data paths, or platform behavior change.

## Git conventions

History uses scoped Conventional Commit-style messages: `feat(scope): ...`, `fix(scope): ...`, `chore(scope): ...`, `update(scope): ...`. Keep messages imperative and scoped.

CI runs on every push to `main`/`dev` and on pull requests: gofmt, `go vet` (host + Windows + macOS), `go test -race`, and a cross-build of all release targets. Pushing a `v*` tag runs the same checks and then publishes archives and `checksums.txt` to GitHub Releases through GoReleaser. Do not tag to test CI; use `workflow_dispatch` or a branch push.

## License

`internal/wallpaper/LICENSE` is the public-domain notice for the merged wallpaper backend. Keep it when modifying that package.
