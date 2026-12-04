# TG Cleaner development contract
- Go + gotd + Wails v3 + Svelte 5. Keep classification independent of GUI.
- Never delete groups, channels, bots, self, pinned or whitelisted chats.
- Only explicit selected IDs with DELETE confirmation. Revalidate on server immediately before actions; revoke must remain false.
- Stop on Telegram RPC error (especially FLOOD_WAIT); never attempt bypass. Add cancellable retry respecting server wait before production.
- Use a test account for integration tests. Do not log OTP, 2FA, session, access hashes or message text.
- MVP uses one local account session and JSON whitelist/audit; migrate to SQLite and OS credential storage before public distribution.
- Next: verify dependency APIs/build on both OS, add QR login, robust deleted-user peer handling, audit partial failures, encrypted sessions, account-scoped whitelist, virtual table, native packaging, code signing, cancellation and tests with mocked Telegram transport.
