<h1 align="center">Hyprhaven</h1>

<p align="center">Tired of your own wallpaper collection? Hyprhaven has you covered</p>

<p align="center"><img src=".repo/images/hero.png" height="400px" align="center" /></p>

## About

Hyprhaven fetches a random wallpaper from [wallhaven.cc](https://wallhaven.cc/) and sets it as your desktop background. It keeps running and rotates the wallpaper on a configurable interval.

It works on Windows, macOS, and Linux using the platform-native wallpaper backends in `internal/wallpaper`.

## Install

### Homebrew (macOS and Linux)

```bash
brew install ktkv419/hyprhaven/hyprhaven
```

This taps [homebrew-hyprhaven](https://github.com/ktkv419/homebrew-hyprhaven) automatically. On Homebrew 7 and newer, the fully qualified install also trusts only this formula.

To run it as a background service:

```bash
brew services start hyprhaven
```

The service uses the default 15-minute interval. See the tap README for upgrade and uninstall steps.

### Windows

1. Either build or download latest version from release

2. Press <kbd>Win</kbd> + <kbd>R</kbd> and type `shell:startup` to open folder with apps that will launch on user login

3. Copy `hyprhaven.exe` to the startup folder

4. Run executable file / Reboot

The release build is a GUI binary without its own console. When it is started from a terminal (`cmd`, PowerShell, Git Bash) it attaches to that console, so `hyprhaven.exe -h` and the normal log lines are printed there. When it is started from Explorer or the startup folder, everything goes to `%LocalAppData%\hyprhaven\hyprhaven.log`.

Running as Administrator is optional and only enables lock-screen mirroring, which writes the policy keys under `HKLM`. Without elevation the desktop wallpaper is still updated, and the log records that the lock screen was skipped. Hyprhaven never relaunches itself: a new launch verifies the PID in `hyprhaven.pid`, stops that process, and takes a named mutex so two copies cannot run at once.

### macOS

1. Build the binary:

    `make build-darwin`

2. Run it:

    `./hyprhaven`

3. No extra permissions are required. Hyprhaven uses the native `NSWorkspace` API, which works on macOS 15 and later.

To start it automatically at login, add a `launchd` agent or simply add the binary to **System Settings → General → Login Items**.

### Linux

Build with `make build-linux` and run it inside a supported desktop session (GNOME, KDE, XFCE, etc.). Wayland compositors need `swaybg`; i3 needs `feh`.

On compositors without a dedicated backend (including Hyprland and sway), hyprhaven uses `swaybg`, then `feh`. Images are scaled with `fill` by default, which keeps the aspect ratio and crops the overflow instead of stretching. Override it with `HYPRHAVEN_MODE` (`fill`, `fit`, `stretch`, `center`, `tile`).

## Build

1. Run makefile

    `make`

_if building using WSL you can run `make build-windows` for the program to run in tray or `make build-windows-debug` for the program to run in CMD_

`make build-darwin` builds for the host architecture. Use `make build-darwin-arm64` or `make build-darwin-amd64` for an explicit target.

## Configuration

These are all optional parameters

The script can be customized using the following command-line flags:

| Flag       | Type     | Default Value | Description                                                                                                          |
| ---------- | -------- | ------------- | -------------------------------------------------------------------------------------------------------------------- |
| `-t`       | `int`    | `15`          | The time interval (in minutes) to wait before setting the wallpaper.                                                 |
| `-pq`      | `int`    | `5`           | The maximum search page to randomly pick a wallpaper from.                                                           |
| `-page`    | `int`    | `0`           | Use one exact search page instead of a random one. `0` keeps the random behavior.                                    |
| `-norepeat` | `int`    | `5`           | Remember the last N wallpaper IDs and skip them. `0` disables the history.                                           |
| `-s`       | `string` | `favorites`   | Sorting: `date_added`, `relevance`, `random`, `views`, `favorites`, `toplist`.                                       |
| `-o`       | `string` | `desc`        | Sorting order: `desc` or `asc`.                                                                                      |
| `-tr`      | `string` | `1M`          | Toplist time range, used with `-s toplist`: `1d`, `3d`, `1w`, `1M`, `3M`, `6M`, `1y`.                                |
| `-c`       | `string` | `111`         | Categories as a three-digit mask (`general`, `anime`, `people`) or names, e.g. `101` or `general,people`.             |
| `-q`       | `string` | `""`          | Search query. Supports the full wallhaven syntax (`+tag`, `-tag`, `@user`, `id:123`, `like:<id>`, ...).               |
| `-p`       | `string` | `100`         | Purity as a three-digit mask (`sfw`, `sketchy`, `nsfw`) or names, e.g. `110` or `sfw,sketchy`.                       |
| `-apikey`  | `string` | `""`          | API key to make user specific/NSFW requests.                                                                         |
| `-sz`      | `string` | `1920x1080`   | The minimum resolution for the wallpaper.                                                                            |
| `-res`     | `string` | `""`          | Exact resolutions to allow, comma-separated (e.g. `1920x1080,2560x1440`). Overrides `-sz`.                              |
| `-r`       | `string` | `landscape`   | The ratio filter: `landscape`, `portrait`, `all`, or one/more `WxH` values (e.g. `16x9` or `16x9,9x16`).             |
| `-color`   | `string` | `""`          | Color filter, comma-separated hex values from the wallhaven palette (e.g. `990000,000000`).                          |
| `-seed`    | `string` | `""`          | Random seed for `-s random` (six letters or digits) to reproduce a shuffle.                                          |
| `-id`      | `string` | `""`          | IDs list to select wallpaper from (like `"45p3m5,1p6d79"`).                                                          |
| `-once`    | `bool`   | `false`       | Set one wallpaper and exit. Useful for testing.                                                                      |
| `-notify`  | `bool`   | `true`        | Show a desktop notification when a wallpaper update fails. Use `-notify=false` to disable it.                        |

All possible values can be referenced from [wallhaven API](https://wallhaven.cc/help/api). Filter values are validated before any request, so a typo fails fast instead of returning an empty search. Only the documented wallhaven color palette is accepted.

`-res` replaces `-sz`: the API ignores exact resolutions when a minimum resolution is sent in the same request.

Recent wallpaper IDs are stored in `<dataDir>/history.json`, so `-norepeat` survives restarts. With the default `-norepeat 5`, every new wallpaper differs from the five most recent ones. If the search pool itself is smaller than the window (for example a two-ID `-id` list with `-norepeat 2`), hyprhaven reports an error instead of repeating a wallpaper.

When `-s random` is used, the seed returned by the first page is reused for the picked page, so the shuffle stays consistent. Without `-apikey`, NSFW purity is automatically disabled.

Downloaded wallpapers are kept in a persistent per-user directory:

- macOS: `~/Library/Application Support/hyprhaven/wallpapers`
- Windows: `%LocalAppData%\hyprhaven\wallpapers`
- Linux: `$XDG_DATA_HOME/hyprhaven/wallpapers` (default `~/.local/share/hyprhaven/wallpapers`)

Set `HYPRHAVEN_DATA_DIR` to override it. The no-repeat history lives next to the wallpapers, at `<dataDir>/history.json`.

## Logs and notifications

Every run writes a log next to the wallpaper files, at `<dataDir>/hyprhaven.log`, and rotates it to `hyprhaven.log.1` once it passes 1 MiB. Logs go to the terminal as well when the process has one, which is how the Windows release build behaves when started from `cmd` or PowerShell.

The log is meant to be enough to debug a report on its own. It records:

- the version, OS/architecture, PID, data directory, and log path
- the effective settings (`-apikey` is reported as `set`/`unset`, never printed)
- the desktop environment on Linux and the wallpaper backend on Windows/macOS
- every HTTP request and response: method, URL (API key redacted), status, size, and duration
- search page results, the selected wallpaper ID/resolution/type, the stored file, and the time spent downloading and applying
- single-instance activity (stopped previous PID, stale PID file, lock acquired)

`hyprhaven -h` lists every flag and the log path, so the help text is also recoverable from the log on a machine without a console.

When a wallpaper update fails, hyprhaven shows a desktop notification (unless `-notify=false`): `notify-send` on Linux, a notification via `osascript` on macOS, and a message box on Windows. Notifications are throttled to one every five minutes per failure streak and reset after a successful update, so a long network outage does not pile them up.

## License

Hyprhaven is released under the MIT License. See [LICENSE](LICENSE).
