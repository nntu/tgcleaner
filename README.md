# TG Cleaner

Go + Wails v3 + Svelte 5 + gotd/td. Desktop-first local Telegram private-chat manager, no external backend.

## Build from source

Install Go 1.26+, Node 22+, and native Wails prerequisites (Xcode Command Line Tools on macOS; WebView2 and required compiler tooling on Windows).

### Quick build scripts
- **macOS / Linux**:
  ```sh
  ./build.sh
  ```
- **Windows (PowerShell)**:
  ```powershell
  .\build.ps1
  ```

### Optional built-in API credentials
By default, users can enter their own `API ID` and `API Hash` from https://my.telegram.org (saved locally after first login). To embed default app credentials at build time (so users can scan the QR code immediately):
1. Copy `.env.example` to `.env` (gitignored) and fill in `TG_API_ID` and `TG_API_HASH` — `build.sh` and `build.ps1` load `.env` automatically, **or**
2. Pass them via environment variables when building:
   ```sh
   TG_API_ID=123456 TG_API_HASH=0123456789abcdef0123456789abcdef ./build.sh
   ```

### Run tests
```sh
go test -v ./...
```

## Usage

1. **Connect**:
   - **QR Code (Recommended)**: Generate a QR code and scan it in Telegram mobile (*Settings → Devices → Link Desktop Device*). Supports 2FA password prompt.
   - **Phone + OTP**: Fallback login with international phone number, login code, and optional 2FA password.
   - **Auto-reconnect**: Reuses saved `session.json` and credentials on startup, or click **Reconnect saved session**.
2. **Scan & Review**:
   - **Scan chats**: Scans main and archived folders for private user dialogs (`PeerUser` only; never groups, channels, bots, self, pinned, or whitelisted chats) and sorts results by priority (`deleted` → `spam` → `suspect` → `normal` → `protected`).
   - **Preview (last 10 messages)**: Click any account row to load its last 10 messages on demand (held in memory only, never logged). Non-contact chats containing gambling or top-up/deposit keywords are flagged as `suspect`.
   - **Filter last 10 msgs**: Batch-scans the last 10 incoming messages of non-contact `normal` chats with rate-limit pacing.
   - Both scan and delete operations can be cancelled mid-flight via **Cancel operation**.
3. **Protect & Clean**:
   - Use the header **Check all** checkbox or **Select candidates** to select eligible chats (`deleted`, `spam`, `suspect`).
   - **Protect** adds selected IDs to the account-scoped whitelist (`whitelist_<accountID>.json`).
   - **Clean selected** requires typing `DELETE`. Before deleting, the server re-checks eligibility (including last 10 messages for `suspect` chats), optionally blocks active accounts, and deletes local chat history only (`Revoke: false`).
   - Respects Telegram `FLOOD_WAIT` with cancellable retry and pacing delays; logs `started`, `deleted`, and `failed` statuses (without message text or secrets) to `audit.jsonl`.

## Local storage & security

The local config directory `TGCleaner` (`os.UserConfigDir()/TGCleaner`) stores:
- `session.json` — Telegram session (plaintext in MVP; keep private on a trusted machine).
- `config.json` — saved `api_id` and `api_hash` (`0600` permissions).
- `whitelist_<accountID>.json` — per-account protected chat IDs (falls back to legacy `whitelist.json` if present).
- `audit.jsonl` — deletion audit log (`id`, `status`, `error`, `time`).

To switch accounts, click **Disconnect**, quit the app, revoke the session in Telegram Devices if needed, and remove `session.json`.

## Verification & remaining roadmap

- Verified: frontend production build (`vite build`), Go unit tests (`go test -v ./...` for `tgcleaner` and `tgcleaner/internal/core`), and macOS binary build (`./build.sh`).
- Not yet run in this environment: Windows `build.ps1` execution and live end-to-end deletion tests against a Telegram test account.
- Remaining before public distribution: encrypted session / OS credential storage, SQLite storage, virtualized table scrolling, native installers/code signing, and mocked Telegram transport integration tests.

References: https://v3.wails.io/quick-start/first-app/ ; https://gotd.dev/docs/authentication/user/ ; https://pkg.go.dev/github.com/gotd/td/telegram/query/dialogs
