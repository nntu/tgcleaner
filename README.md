# TG Cleaner

> **Language / Ngôn ngữ:** English | [Tiếng Việt](README.vi.md)

**TG Cleaner** is a desktop-first, local Telegram private-chat cleaner built with **Go + Wails v3 + Svelte 5 + gotd/td** (no external backend).

## Purpose

Over time, personal Telegram accounts accumulate "junk" and spam private chats — deleted accounts, scam/fake accounts, and unsolicited messages (gambling, top-up/deposit promos, fake job offers, crypto airdrops). **TG Cleaner** helps you quickly identify, review, whitelist, and safely remove those unwanted private chats from your own chat history while strictly protecting groups, channels, bots, contacts, pinned chats, and whitelisted accounts.

## Features

- **Flexible Login**:
  - **QR Code (Recommended)** via Telegram mobile (*Settings → Devices → Link Desktop Device*), with 2FA password support.
  - **Phone + OTP** fallback.
  - **Auto-reconnect** when `session.json` and saved/default credentials exist.
- **Prioritized Scan & Filtering**:
  - **Scan chats**: Scans main and archived folders for private user dialogs (`PeerUser` only) and sorts results by priority (`deleted` → `spam` → `suspect` → `normal` → `protected`).
  - **On-demand 10-message preview**: Click any row to view its last 10 messages (held in memory only, never logged) and automatically flag gambling/top-up keywords.
  - **Filter last 10 msgs**: Batch-checks the last 10 incoming messages of non-contact `normal` chats with rate-limit pacing.
  - **Custom Keywords**: Add, remove, or reset suspect keywords directly in the UI (persisted in `keywords.json`).
- **Safe Deletion**:
  - Header **Check all** checkbox or **Select candidates** for eligible chats (`deleted`, `spam`, `suspect`).
  - **Protect** adds accounts to per-account whitelist (`whitelist_<accountID>.json`).
  - **Clean selected** requires typing `DELETE`, re-validates eligibility on the server right before deleting, optionally blocks active accounts, and deletes local history only (`Revoke: false`).
  - Cancellable `FLOOD_WAIT` retry, pacing delays, **Cancel operation**, and `audit.jsonl` tracking (`started` / `deleted` / `failed`).
- **Bilingual UI & Diagnostics**:
  - Instant **English / Vietnamese (`EN` / `VI`)** switcher.
  - Built-in **API ID & Hash Guide** and **Error logs** viewer (`errors.log`, safe metadata only — no OTP, 2FA, session, or message text).

## Build from source

Install Go 1.26+, Node 22+, and native Wails prerequisites (Xcode Command Line Tools on macOS; WebView2 and required compiler tooling on Windows).

### Quick build scripts
- **macOS / Linux** (builds `tgcleaner`, packages `TG Cleaner.app` with `AppIcon.icns`, and runs `codesign`):
  ```sh
  ./build.sh
  ```
- **Windows (PowerShell)** (embeds `appicon.ico` + version metadata via `go-winres`, builds `tgcleaner.exe`, and optionally signs):
  ```powershell
  .\build.ps1
  ```

### Optional built-in API credentials
By default, users enter their own `API ID` and `API Hash` from https://my.telegram.org (saved locally after first login). To embed default app credentials at build time:
1. Copy `.env.example` to `.env` (gitignored) and fill in `TG_API_ID` and `TG_API_HASH` — `build.sh` and `build.ps1` load `.env` automatically, **or**
2. Pass them via environment variables when building:
   ```sh
   TG_API_ID=123456 TG_API_HASH=0123456789abcdef0123456789abcdef ./build.sh
   ```

### Run tests
```sh
go test -v ./...
```

## Local storage & security

The local config directory `TGCleaner` (`os.UserConfigDir()/TGCleaner`) stores:
- `session.json` — Telegram session (plaintext in MVP; keep private on a trusted machine).
- `config.json` — saved `api_id` and `api_hash` (`0600` permissions).
- `whitelist_<accountID>.json` — per-account protected chat IDs (falls back to legacy `whitelist.json` if present).
- `keywords.json` — custom suspect keywords.
- `audit.jsonl` — deletion audit log (`id`, `status`, `error`, `time`).
- `errors.log` — safe error log for troubleshooting.

To switch accounts, click **Disconnect**, quit the app, revoke the session in Telegram Devices if needed, and remove `session.json`.

## Author

- **Name**: Nguyễn Ngọc Tú
- **Email**: ngoctuct@gmail.com
- **GitHub**: https://github.com/nntu

## Disclaimer & Privacy

- **100% Local**: TG Cleaner runs strictly on your own device and connects directly to official Telegram servers only. It **never** sends contacts, chat lists, message contents, or credentials to any external or private server.
- **Message Scanning**: When you explicitly confirm reading the last 10 messages (via Preview or Filter last 10 msgs), messages are inspected temporarily in RAM only and are **never** stored on disk or logged.
- **Irreversible Deletion**: Deleting chat history cannot be undone. Always review selected accounts carefully before typing `DELETE`. The author assumes no liability for accidental data loss.

## License

Released under the [MIT License](LICENSE).

References: https://v3.wails.io/quick-start/first-app/ ; https://gotd.dev/docs/authentication/user/ ; https://pkg.go.dev/github.com/gotd/td/telegram/query/dialogs
