# Security audit — Passbookii

Scope: `backend/` (Go) and `frontend/` (React/TS) at the revision with mandatory
TOTP, MCP, import/export, 10-language i18n with RTL, system theme and the
first-paint `theme-init.js`.

Method: manual review of every handler, middleware, crypto path and frontend
data sink, plus live checks (headers, rate limiting, body caps, scope
enforcement, TOTP replay, enroll-token replay, CSV injection, error-code output).

## Findings

| # | Severity | Area | Finding | Status |
|---|----------|------|---------|--------|
| 1 | High | Auth | No throttling on login/register/MFA → online brute force | Fixed |
| 2 | High | DoS | Request bodies read without limit (import) → memory exhaustion | Fixed |
| 3 | High | Auth | A password alone yielded a session; MFA was optional | Fixed (mandatory) |
| 4 | High | Auth | A still-valid `enroll` token could re-enable MFA and mint a session after enrolment | **Fixed (this round)** |
| 5 | Medium | DoS | Argon2id (64 MiB/op) with no concurrency bound → memory exhaustion | **Fixed (this round)** |
| 6 | Medium | Auth | TOTP codes replayable within their validity window | Fixed |
| 7 | Medium | XSS | Item URL rendered into `href` → `javascript:`/`data:` XSS | Fixed |
| 8 | Medium | Export | CSV formula injection in exported files | Fixed |
| 9 | Medium | Web | Missing security headers (CSP, frame options, nosniff) | Fixed |
| 10 | Low | DoS | HTTP server had no read/write/idle timeouts (slowloris) | Fixed |
| 11 | Low | CORS | Origin reflected with `Allow-Credentials` unconditionally | Fixed |
| 12 | Low | Config | Short/weak `JWT_SECRET` accepted | Fixed |
| 13 | Low | Crypto | bcrypt truncates >72-byte passwords silently | Fixed |
| 14 | Low | Web | Missing COOP / CORP / cross-domain-policy headers | **Fixed (this round)** |
| 15 | Low | Privacy | Login timing / register response enable user enumeration | Accepted |
| 16 | Medium | Session | JWT kept in `localStorage` (XSS-exfiltratable) | Mitigated |
| 17 | Low | Ops | No per-token revocation; `sslmode=disable` default; no in-app TLS | Accepted |
| 18 | Low | MCP | Tool output may carry prompt-injection text from stored notes | Accepted |
| 19 | Low | Auth | Trust-on-first-use window: whoever first enrols TOTP owns the account | Accepted |

## This round

**#4 — enrol-token replay.** `enableTOTP` only checked for a pending secret, so
an `enroll` token (15 min) remained usable after the account enabled MFA: a
valid current TOTP code would re-enable and return a full session. It now returns
`mfa_already_enabled` when `users.totp_enabled` is true, matching `mfa/setup`.
Verified: replaying `enroll/confirm` and `enroll/setup` both return
`{"error":"mfa_already_enabled"}`.

**#5 — Argon2 concurrency.** `crypto.DeriveKey` (Argon2id, `time=3, memory=64 MiB,
threads=4`) is reached by encrypted export/import. Concurrent requests could
allocate 64 MiB each. A size-2 semaphore now bounds concurrent derivations to
~128 MiB, so a client cannot exhaust memory (the box has ~1.6 GiB).

**#14 — isolation headers.** Added `Cross-Origin-Opener-Policy: same-origin`,
`Cross-Origin-Resource-Policy: same-origin` and
`X-Permitted-Cross-Domain-Policies: none` alongside the existing CSP, HSTS
(when TLS), `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`,
`Permissions-Policy` and `Cache-Control: no-store` on `/api/*`.

Re-verified this round: error responses contain only stable codes (no text),
`enroll`/`mfa` scoped tokens are rejected by vault/transfer/MCP, TOTP replay is
rejected while the same code still enrols, CSV round-trips neutralise formulas,
and there is no raw SQL or secret logging.

## Verified sound

- **SQL injection** — GORM parameter binding / static SQL only; no
  `Raw`/`Exec`/Sprintf-built queries.
- **JWT** — HS256 enforced, signing method and `scope` checked per route;
  `alg:none`/confusion rejected. `enroll` (15 min) and `mfa` (5 min) tokens only
  reach their own endpoints.
- **IDOR** — every item access is scoped by `user_id`; MCP is stateless and
  re-binds each request to its token's user.
- **Crypto** — AES-256-GCM with a fresh random nonce per message; per-user DEK
  wrapped by `ENCRYPTION_KEY`; TOTP secrets and custom fields encrypted at rest;
  bcrypt for passwords and recovery codes; Argon2id for encrypted backups.
- **TOTP** — replay-protected on login, constant-time comparison, no self-lock on
  enrolment.
- **CSP** — `script-src 'self'` only; the pre-paint `theme-init.js` is a
  same-origin file, so no inline/nonce relaxation was needed.
- **Path safety** — the SPA fallback resolves paths through `embed.FS`
  (`fs.Stat`), so `..` cannot escape the embedded assets.
- **Frontend** — React escapes all rendered text; no `dangerouslySetInnerHTML`;
  external URLs restricted to http/https.
- **Logging** — no request bodies or secrets are logged.

## Recommendations (not blockers)

- Terminate TLS at a reverse proxy; keep HSTS there. Use `sslmode=require` (or
  stronger) for non-local Postgres.
- Move the session from `localStorage` to a `Secure; HttpOnly; SameSite` cookie
  with CSRF protection to remove the XSS-exfiltration risk.
- Add server-side token revocation and an audit log of auth/vault access.
- Consider a shorter default API-token lifetime and per-token scopes.

## Accepted risks

- **Trust on first use** (#19): mandatory MFA protects an account only after it
  enrols. Anyone who knows the password of a never-enrolled account can complete
  enrolment. This is inherent to self-service enrolment; mitigate by having
  admins pre-enrol or by gating the first login out of band.
- **User enumeration** (#15) via `email_taken` and login timing.
- **localStorage session** (#16), mitigated by the strict CSP and no inline
  script; a migration to cookies is recommended.
- **No revocation**, DB TLS default and MCP prompt-injection surface (#17, #18).
