# Configuration Guide

MeowFlixEmby is configured via a single YAML file (`meowflix.yaml`). Copy the example template
to get started:

```bash
cp configs/meowflix.example.yaml meowflix.yaml
```

Sensitive fields can be overridden via environment variables so you don't have to store
credentials on disk:

| Variable | Field |
|:---|:---|
| `MEOWFLIX_SERVER_ADDRESS` | `server.address` |
| `MEOWFLIX_USERNAME` | `server.username` |
| `MEOWFLIX_PASSWORD` | `server.password` |
| `MEOWFLIX_API_KEY` | `server.api_key` |
| `MEOWFLIX_OPENLIST_TOKEN` | `openlist.token` |

---

## Quick Start (Minimal Config)

At minimum you only need to change 3 things:

```yaml
server:
  type: emby                  # emby | jellyfin
  address: http://192.168.1.10:8096   # ← Your server URL
  username: alice             # ← Your username
  password: "your-password"   # ← Your password
```

> **Note:** Only **username + password** works as a Play On / Cast target.
> API Key alone cannot register as a castable device.

---

## Full Configuration Reference

### `server` — Media Server Connection

```yaml
server:
  type: emby                              # emby | jellyfin
  address: https://emby.example.com       # Required — must start with http:// or https://
  username: alice
  password: ""
  api_key: ""                             # Optional fallback (cannot act as cast target)
  device_name: "MeowFlix (Living Room)"   # Name shown in the Play On / Cast list
  skip_tls_verify: false                  # Set to true for self-signed certs
```

### `playback` — Path Mapping & Routing

```yaml
playback:
  # Map server-side paths to locally mounted drives (NAS scenario)
  path_maps:
    - src: /mnt/disk1          # Server path prefix
      dst: E:\                 # Local drive letter or mount point
    - src: /mnt/disk2/media
      dst: F:\media

  # Force direct-disk playback when these prefixes match
  force_disk_prefixes: []

  # Direct-URL hosts for strm / cloud-drive sources
  direct_url_hosts: []

  path_check: false            # Verify file exists after path translation (NFC/NFD aware)
  one_instance: false          # Limit player to a single instance
```

**Routing priority:** locally mounted disk (with `path_check` verification) → Openlist direct link → HTTP stream from server.

### `players` — Player Selection & Preferences

```yaml
players:
  default: mpv                  # Default player key
  fullscreen: false             # Launch players in fullscreen mode

  # Route specific media to a different player based on path keywords
  by_path:
    - player: vlc
      match: [".iso", "__bdmv"]

  # Executable paths — only fill in players you actually have
  exe:
    mpv: C:\Green\mpv\mpv.exe
    vlc: C:\Green\vlc\vlc.exe
    mpc-hc: C:\Program Files\MPC-HC\mpc-hc64.exe
    potplayer: C:\Program Files\DAUM\PotPlayer\PotPlayerMini64.exe
    # generic: C:\Path\To\AnyPlayer.exe   # Optional: any launch-only player
```

| Player | Remote Control | Notes |
|:---|:---|:---|
| **mpv** | Full (pause, seek, volume, mute, subtitle/audio track, message, auto-next) | Recommended |
| VLC | Mostly (HTTP interface: pause, seek, volume, tracks, stop) | DisplayMessage silently ignored |
| MPC-HC | Mostly (Web interface: pause, seek, volume, mute, stop, prev/next) | Must enable Web UI in MPC options |
| PotPlayer | Start/stop only | No runtime control or progress sync |
| Generic | Start/stop only | Any executable |

### `openlist` — Cloud Drive Direct Link (AList Compatible)

Allows players to stream directly from cloud drives, bypassing server relay.

```yaml
openlist:
  host: ""                     # e.g. http://192.168.31.10:5255 — leave empty to disable
  token: ""                    # AList API key

  # Map server-side path prefix → openlist path prefix
  # dst can be empty for root mapping
  path_maps:
    - src: /volume1/video
      dst: ""
```

### `subtitle` — Subtitle Selection

```yaml
subtitle:
  # Priority order — first keyword match wins
  priority: ["中英", "双语", "简", "chi", "ass", "srt"]
```

### `version` — Multi-Version Selection

```yaml
version:
  # Priority order for multi-version media (e.g. different resolutions)
  prefer: ["remux", "2160", "1080"]
```

### `log` — Logging

```yaml
log:
  level: info                  # debug | info | warn | error
  file: ./meowflix.log
  mask_sensitive: true         # Mask tokens/domains in log output
```

### `ui` — Local Settings Page

```yaml
ui:
  enabled: true
  listen: 127.0.0.1:18096      # loopback addresses only
  theme: auto                  # auto (follow the system) | light | dark
  language: auto               # auto (follow the system) | zh | en
```

The settings page has two entry points:

- **Double-click `meowflix.exe`.** If an instance is already running (started by
  "2-启动.bat", autostart, the Windows service or `-config` on the command line), this only
  opens its settings page and never starts a second daemon. If none is running, it starts
  the program the usual way and opens the page. Double-click uses `meowflix.yaml` next to the exe.
- **Tray menu → 打开设置** (needs `tray.enabled`).

Typing the address into a browser only shows a hint page. Each opening uses a one-time
link; the browser session then stays valid for 12 hours. How it works: the running daemon
writes the page address and a random launch key to `.meowflix-instance.json` next to the
config file, and the double-clicked exe trades the key for a one-time link. Anyone who can
read that file can already read the config file.

On the page you can edit every setting in the form, or switch to the "YAML 编辑" tab to
edit the raw file.

The page has a light and a dark theme, set by `ui.theme` (default: follow the system) or
under "界面与托盘"; the ◐ button at the top right switches it for the current window.

The language is set by `ui.language` (default: follow the system), Chinese or English, and
applies to the settings page, the library and the tray menu; the 文/A button at the top right
switches it for the current window. Titles, overviews and other library data come from the
media server and are shown as they are.

The page opens in MeowFlixEmby's own window (WebView2, the Edge engine built into Windows):
no address bar, and the title bar color, title and icon follow the page's light/dark theme
and icon style (Windows 11 recolors the title bar; Windows 10 switches light/dark only).
Only one window is open at a time; opening it again focuses it. Without the WebView2 runtime
it falls back to an Edge / Chrome app window, then to the default browser.

### Library: Home, Movies, TV

The 主页 / 电影 / 剧集 tabs at the top browse your media server, and Play plays on **this
machine's player** through the same path as "Play On → MeowFlix" in the web client (local
disk → cloud direct link → server stream), with progress synced back.

- **Home**: continue watching, next up, and the latest additions of each movie / TV library, with a banner for what you are watching.
- **Movies / TV**: filter by library; sort by date added, release date, name, rating or year.
- **Detail page**: overview, rating, genres, cast. For series, switch seasons and see per-episode progress; clicking an episode plays from it with the whole season queued (previous/next and auto-next work).
- The search box finds movies, series and episodes. While something plays, a bar at the top shows progress with pause/stop/previous/next.
- Images are proxied by the daemon, so the page never sees the server address or token. Browsing needs username + password login (api_key alone cannot browse).

### Start Methods (Windows)

The "运行方式" card on the settings tab manages how MeowFlixEmby starts, with the same
effect as the scripts in `deploy/windows`:

| Method | What it does | Rights |
|:---|:---|:---|
| Autostart | Runs in the background at login (no console window), via the current user's Run key | No admin |
| Windows service | Runs at boot without login; no tray icon in service mode | Install/start/stop/uninstall show a UAC prompt |
| Foreground | Double-click `meowflix.exe` or "2-启动.bat"; always available | — |

Use autostart or the service, not both: installing the service removes an autostart entry
that points at this install. After you install or start the service from a normal
instance, that instance exits and the service takes over; the settings page reopens once
the service is up.

The same card can **create a desktop shortcut** "MeowFlixEmby". Double-clicking it opens
the settings page and starts the program first if needed. It runs
`meowflix.exe -settings -config <config path>`, and its icon follows `tray.icon`. Changes are validated
before they are written; saving from the form keeps the comments in your config file.
If the config file is missing or invalid, the daemon stays up with the settings page
available so you can fix it.

The page listens on loopback only and rejects requests from other sites (Host and
Origin checks), so other devices on the LAN cannot reach it.

### `tray` — System Tray Icon

```yaml
tray:
  enabled: false               # off by default (as before the tray existed). Windows only; not shown as a service
  icon: classic                # logo style: classic | screen | line | night
```

`icon` sets both the tray icon and the settings page icon, and switches as soon as you
save. You can also pick it under "界面与托盘" on the settings page:

![Logo styles](../assets/logo-styles.png)

| Value | Look |
|:---|:---|
| `classic` (default) | White cat head with a play-button face on an orange-red tile |
| `screen` | A TV screen with cat ears on a purple tile |
| `line` | White outline cat head on a teal disc |
| `night` | Golden cat head under stars on dark blue; suits dark taskbars |

Menu: open settings, check for updates / install update, reload config, open log, quit.
Left-clicking the icon opens the settings page. With the hidden-console autostart, the
tray is how you quit the program. Disabling the tray at runtime applies immediately;
enabling it again after that needs a restart.

### `update` — Auto Update

```yaml
update:
  enabled: true                # periodic check; first check 1 minute after start
  auto_install: false          # install new versions automatically
  interval_hours: 24
  prerelease: false
  repo: EasyTidy/MeowFlixEmby
  api_base: https://api.github.com
  mirror: ""                   # download mirror, see below
```

Updates come from GitHub Releases. Install steps: download the archive for this
platform → verify it against the release's `SHA256SUMS.txt` → run the new binary with
`-version` → replace the running executable (the old one is kept as `meowflix.exe.old`
and removed on the next start) → restart. If something is playing, the restart waits
until playback ends.

`mirror` is for networks where GitHub downloads are slow or blocked. Two forms:

| Form | Example | Request sent |
|:---|:---|:---|
| Prefix | `https://ghfast.top/` | `https://ghfast.top/https://github.com/…/meowflix_….zip` |
| Template | `https://example.com/get?u={url}` | `{url}` is replaced by the original URL |

The mirror only applies to downloads (archive and checksum file). The latest version is
looked up through `api_base`; if the API fails, the daemon reads the
`github.com/<repo>/releases/latest` redirect through the mirror instead.

Development builds (`dev` or `git describe` versions) only report new versions and
never auto-install. As a Windows service, the process exits after updating and the
service's failure-restart policy starts the new version.

### Config Hot Reload

The daemon checks the config file every second; a saved change applies within about
2 seconds:

- changes to `log`, `ui`, `tray` and `update` apply immediately without touching the cast session;
- other changes (server, players, path maps, ...) rebuild the cast session; if something is playing, this waits until playback ends;
- an invalid new config is rejected and the previous one stays in use; the error shows in the log and on the settings page.

---

## Windows: Double-Click Setup (No CLI)

If you downloaded the release `.zip`, extract it and double-click `1-首次设置.bat`.
It creates `meowflix.yaml` from the template and opens it in Notepad.

See the full [Getting Started Guide (Windows)](Getting-Started-Windows.md) for step-by-step instructions.

---

## Running

```bash
# Foreground (Ctrl+C to stop)
meowflix -config meowflix.yaml

# Different config path
meowflix -config /path/to/custom.yaml

# Show version
meowflix -version
```

For auto-start, see [Running Modes](../README.md#running-modes) in the main README.
