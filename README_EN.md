# FeedWatch Desktop

[简体中文](README.md) | English

FeedWatch Desktop is a cross-platform desktop app built with Go and the native UI of [mygo](https://github.com/egoist/mygo) (Windows, macOS and Linux). It subscribes to GitHub repository Releases or Atom feeds. When a new release is found, it shows a self-drawn notification bubble in a screen corner by default (bottom-right and expanding upward on Windows and KDE, top-center and expanding downward on GNOME, top-right and expanding downward on macOS and other Linux desktops), and it can be switched to a system notification in Settings.

## Features

- Supports GitHub REST (`owner/repo`) and Atom/RSS feeds.
- My Subscriptions: a split view with the subscription list and the latest releases, with keyword filtering, group filtering, sorting by name / subscription time / last update, and release-list filters for unread-only and search.
- Releases and release notes: clicking a release row opens the full release notes (preserving original line breaks, selectable text) and marks that release as read; the dialog has an "Open original link" button, and a read release can be marked as unread again.
- Subscription management: adding a subscription discovers Atom/RSS URLs automatically, or you can enter them manually; edit the release scope (stable only / prerelease only / all) and include/exclude/version regex filter rules with instant testing; supports subscription groups and per-subscription check intervals.
- Catalog: a built-in read-only catalog for one-click subscriptions to common projects.
- Checks and history: run a check now and see the current round progress with a per-subscription result summary; the release history limit per subscription is configurable.
- Notification bubble: a deck that groups releases from the same batch into one card per feed, collapsed by default and expanded on hover, showing up to 5 cards with scrolling for the rest; hovering pauses the display countdown. Each card has "View" (opens the main window and selects that subscription under My Subscriptions) and "Close" (removes only that card). Windows and KDE place it bottom-right expanding upward, GNOME top-center expanding downward, and macOS and other Linux desktops top-right expanding downward.
- Notification method: switch in Settings between "Bubble deck" (the built-in notification deck) and "System notification" (shown through the system notification center, keeping a history and following Do Not Disturb; clicking the notification opens the main window and focuses the matching subscription).
- Notification rules: separate switches for showing notifications and playing a sound; a per-subscription notification mode override (follow global / card + sound / sound only / silent), and a stricter notification mode while a fullscreen window or listed processes are running.
- Notification duration: applies to the bubble deck, defaults to 5 seconds, and can be set to 3/5/10/15/30 seconds in Settings.
- Launch at login: can be enabled or disabled in Settings; when enabled, the app starts to the tray on login without showing the main window.
- Single instance: launching the app again does not open a second process; instead it brings the running instance's main window forward.
- Tray: closing the main window hides it to the system tray, and the tray icon shows an unread dot when there are unread releases; double-clicking the icon shows the main window, and a single or right click opens a menu (show main window, check for updates now, a notification settings submenu with show notifications / play sound, open live log, settings, quit). The notification checkboxes reopen the tray menu in place so both switches can be adjusted in one session.
- Global GitHub token: configures a fallback token in Settings for subscriptions without their own token; each subscription can override it with a separate token.
- Proxy support: configure an `http://` or `socks5h://` proxy in Settings (also compatible with `https://` and `socks5://`).
- Theme: light, dark or follow system, defaulting to light.
- Multilingual: built-in Simplified Chinese (source language) and English, switchable in Settings; copy `<exe dir>/locales/zh-Hans.json` or `en.json`, translate it and place it in the same directory to add another language.
- Backup and migration: export or import settings and state as JSON in Settings (including subscriptions, settings and read records); importing replaces the current data and restarts the app automatically.
- Window state: remembers the previous window size, position and display.
- About and updates: project homepage and feedback links, a stable/prerelease update channel, and update checks against GitHub Releases.

## Requirements

- Windows, macOS or Linux
- Go 1.27.5 or newer (see `go.mod`)

## Build and Run

The examples below use Windows:

```bash
go build -o feedwatch.exe .
```

Inject a version at build time (shown on the About page):

```bash
go build -ldflags "-X feedwatch/internal/ui.AppVersion=v0.5.0" -o feedwatch.exe .
```

Run:

```powershell
.\feedwatch.exe
```

## Package Installers

The project is configured for mygo packaging (`mygo.json`); use `go tool mygo` to build the app and the Windows installer:

```powershell
go tool mygo build -platform windows/amd64
```

Output goes to `build/windows-amd64/`, containing the app and `feedwatch-setup-<version>-<arch>.exe`. The first Windows build downloads NSIS automatically to `%LOCALAPPDATA%\mygo`. The installer installs to `%LOCALAPPDATA%\Programs\FeedWatch` by default and needs no administrator rights.

A version can be specified, or only the executable built:

```powershell
go tool mygo build -platform windows/amd64 -version 0.5.0
go tool mygo build -platform windows/amd64 -skip-installer
```

The `version` in `mygo.json` is injected into the app and installer and shown on the About page in Settings.

### Automated Releases

Pushing a `v*` tag makes `.github/workflows/release.yml` build installers on macOS, Windows and Linux and create a GitHub Release:

```bash
git tag -a v0.5.0 -m "FeedWatch 0.5.0"
git push origin v0.5.0
```

- Artifacts include `feedwatch-<version>.dmg`, `feedwatch-setup-<version>-amd64.exe` / `-arm64.exe`, and Linux tar.gz / deb / rpm packages.
- Tags whose version contains `-` (such as `v0.5.0-beta.1`) are marked as prereleases automatically.
- The Release body prefers the annotated tag message and appends GitHub's generated changelog.

## Data Storage

The app does not write to `%APPDATA%`; all runtime data stays beside the executable:

- Settings and subscription state: `<exe dir>/data/feedwatch.db` (SQLite)
- Runtime log: `<exe dir>/logs/latest.log`
- Crash log: `<exe dir>/logs/crash.log`
- Chosen UI language: `<exe dir>/data/locale`
- External language files: `<exe dir>/locales/<BCP 47>.json`

Runtime logs use JSON Lines, one record per line with `time`, `level`, `msg` and structured fields for scripts or log systems; logging is enabled by default at `info`. On each start and at daily midnight, the current `latest.log` is renamed to `2006-01-02_15-04-05.log` and a new `latest.log` is created; archives older than 7 days are removed automatically, while `crash.log` is never removed. Logging can be disabled or set to `debug` / `info` / `warn` / `error` under Settings - Logs; the "View logs" entry in the Logs card opens a live viewer window for `latest.log` (with show level, auto scroll, keyword filter, clear and pin on top) or locates the log file directly in the file manager.

Main configuration fields:

- `repos`: subscription list, per-subscription token, release scope and filter rules
- `github_token`: global GitHub token; GitHub subscriptions with a global or per-subscription token check release metadata in a GraphQL batch first and fetch full release bodies and history over REST only when something is new; subscriptions without a token use REST directly
- `http.proxy`: proxy address
- `notify.channel`: notification method (`bubble` self-drawn deck / `native` system notification)
- `notify.duration`: bubble deck display duration
- `notify.card_enabled` / `notify.sound_enabled`: show notifications and play sound switches
- `notify.fullscreen_mode` / `notify.process_mode` / `notify.processes`: fullscreen and process notification rules
- `log.enabled`: whether to write the file log
- `log.level`: log level (`debug` / `info` / `warn` / `error`)
- `poll`: check interval, run on start, concurrency, request spacing and release history limit
- `update.channel`: update channel (`stable` / `prerelease`)
- `theme`: UI theme (`light` / `dark` / `auto`)

## Multilingual and Language Files

Built-in languages are Simplified Chinese (source language) and English (`en`). The UI language can be set under Settings - Preferences - Language to "Follow system" or any available language; the choice is stored in `<exe dir>/data/locale`, and missing or invalid languages fall back to Simplified Chinese. Logs (JSON Lines under `logs/`) are not translated.

To add a language, place a language file in `<exe dir>/locales/`:

1. Copy `<exe dir>/locales/zh-Hans.json` (source language) or `<exe dir>/locales/en.json` (English) and rename it to the target BCP 47 tag, such as `zh-Hant.json` for Traditional Chinese or `ja.json` for Japanese. The file name must be a valid BCP 47 tag (`zh-Hans`, `zh-CN` and similar; invalid names such as `zh_hans` are skipped).
2. Translate the values; keep placeholder names in entries with `{name}` placeholders, and update the `@` metadata as needed (`description`, `placeholders` types; `en.json` has no metadata, and missing keys fall back to the source language).
3. Put the file back in `<exe dir>/locales/` and open the Language drop-down in Settings to rescan, or restart the app.
4. Choose the new language in the language list to apply it.

Notes: `zh-Hans.json` and `en.json` are built-in language templates; an external file with the same name never overrides built-in messages. Opening the Language drop-down in Settings rescans the language directory each time, and a scan failure shows a toast. Files with invalid names, broken JSON or missing keys are skipped and logged (`external language file skipped`) without affecting other languages or the UI. Untranslated keys fall back to the source language (Simplified Chinese). Under source runs such as `go run`, runtime language files are written to the temporary executable directory's `locales/` and never to the repository's `resources/locales/`.

## Usage

1. Add a subscription from My Subscriptions or Catalog; pasting a project page or any URL detects available Atom/RSS URLs automatically, or enter an `owner/repo` (GitHub) or feed URL directly.
2. GitHub subscriptions can choose a release scope (stable only / prerelease only / all) and edit include/exclude/version regex filter rules (matching results can be tested instantly); Atom subscriptions always fetch all entries and do not distinguish stable from prerelease.
3. To raise the GitHub API rate limit, enter a token under Settings - GitHub global settings; enter a separate token on a subscription when it needs a different one.
4. To reach GitHub through a proxy, enter the proxy address under Settings - Network proxy, for example `http://127.0.0.1:7890` or `socks5h://127.0.0.1:1080`.
5. New-release notifications use the bubble deck and show for 5 seconds by default; the notification method can be switched to a system notification under Settings - Notifications. In bubble mode, hovering over the notification deck expands the cards and pauses the countdown; clicking "View" opens the main window and focuses the matching subscription, while "Close" removes only that card. Clicking a system notification also opens the main window and focuses the matching subscription. Notification rules can set the notification mode while a fullscreen window or listed processes are running.
6. Click a release row to view the full release notes and mark it read; read releases can be marked unread again, and the release list can be switched to "Unread only" or searched by title.
7. Export or import settings and state under Settings - Backup and migration; importing replaces the current settings and read records and restarts the app automatically.
8. For troubleshooting, set the level to `debug` under Settings - Logs and inspect `logs/latest.log` (use "View logs" to open the live log window or locate the file); disable logging when it is not needed.

## Development

```bash
go fix --diff ./...
go vet ./...
go build ./...
go test ./...
```

Project layout:

- `main.go`: app entry, tray and window wiring
- `internal/ui`: native UI, settings page, subscription page, notification bubbles and system notifications
- `internal/app`: app state, settings operations, notification dispatch, update checks and tray
- `internal/config`: configuration model, defaults and validation
- `internal/storage`: SQLite persistence (including window state)
- `internal/watcher`: polling, deduplication and notification scheduling
- `internal/source`: GitHub / Atom sources
- `internal/filter`: version extraction and stable-release filtering
- `internal/notifier`: notification rendering and desktop channel
- `internal/localepack`: external language file scanning, fallback and template copying
- `resources/`: assets copied to the packaged output (app icon `icon.png`); `resources/locales/` holds the built-in language files `zh-Hans.json` (source language) and `en.json` (shared by installer and app) plus the accessor functions in `catalog_gen.go` generated by `mygo generate` (mygo ignores Go sources when packaging), so packaged language files live directly in `locales/` of the output. After changing messages, run `mygo generate`; no separate template copy needs to be maintained.
- `spec/`: feature specification documents

## License

This project is licensed under the [GNU General Public License v3.0](LICENSE).
