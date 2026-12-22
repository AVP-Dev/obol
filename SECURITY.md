# Security Policy

## Scope & Security Model

Obol is designed as a **single-owner, self-hosted** personal work accounting and mini-CRM system. It is recommended to run it behind a trusted private network (LAN / WireGuard / Tailscale) or an HTTPS reverse proxy (Caddy / Nginx) when exposed beyond localhost.

### Built-in Security Measures

- **Passwords & Sessions:** Passwords are stored exclusively as `bcrypt` hashes (`golang.org/x/crypto/bcrypt`). Session tokens are cryptographically random (`32` bytes), stored only as `SHA-256` hashes in SQLite, and delivered via `HttpOnly` + `SameSite=Lax` cookies (`Secure` on HTTPS / `X-Forwarded-Proto: https`). Changing the password revokes all other active sessions.
- **Brute-Force Protection:** `POST /api/auth/login` enforces an in-memory per-IP rate limiter (`8` failed attempts per minute → `429 Too Many Requests`). `X-Real-IP` is honored only from loopback proxies (or private-network proxies when `OBOL_TRUST_PRIVATE_PROXY=true`).
- **Database & Query Safety:** All SQL queries use parameterized statements with `PRAGMA foreign_keys = ON`. Domain queries are scoped by `user_id` and `work_profile_id`.
- **Telegram & Backup Hygiene:** Bot tokens are masked in UI/API responses and redacted from Telegram HTTP transport errors. Automated/manual SQLite backups sent to Telegram are sanitized via `settings.SanitizeBackupFile` (stripping `telegram_bot_token` and active `sessions`, then running `VACUUM`).
- **Input & Export Hardening:** JSON request bodies are capped at `2 MB`, CSV exports neutralize formula-injection prefixes (`=`, `+`, `-`, `@`, `\t`, `\r`), and baseline HTTP security headers (`X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN`, `Referrer-Policy: strict-origin-when-cross-origin`) are enabled.

### Operational Recommendations

- Use a strong, unique password on initial setup (the enforced minimum is `6` characters; use `12+` characters for any internet-facing instance).
- Keep your `TELEGRAM_BOT_TOKEN` and SQLite database backups private — local backups (`.sqlite` files downloaded from the web UI or created by `scripts/auto-update.sh`) contain your full database including settings.
- Do not expose port `8080` directly to the public internet without HTTPS.

## Reporting a Vulnerability

Please do **not** open a public issue with exploit details, credentials, or live server information.

Report vulnerabilities privately via GitHub Security Advisories:
https://github.com/AVP-Dev/obol/security/advisories/new
