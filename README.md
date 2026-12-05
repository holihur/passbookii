# Passbookii

A self-hosted account & password manager. Go + GORM + PostgreSQL on the backend,
React + TailwindCSS + shadcn/ui on the frontend, shipped as a **single Go binary**
(the built frontend is embedded). Includes **TOTP two-factor authentication** and a
built-in **MCP server** so AI agents can work with the vault.

```
┌──────────────┐    HTTPS/JSON     ┌──────────────────────────────┐
│ React SPA    │ ────────────────► │ Go (Gin) API                 │
│ embedded in  │ ◄──────────────── │  • JWT auth + TOTP MFA       │
│ the binary   │                   │  • AES-256-GCM vault crypto  │
└──────────────┘                   │  • MCP (streamable HTTP)     │
                                   └──────────────┬───────────────┘
                                                  │ GORM
                                          ┌───────▼────────┐
                                          │  PostgreSQL    │
                                          └────────────────┘
```

## Features

- Email + master-password accounts (`bcrypt`)
- Vault items with title, username, password, URL, notes, category, favorite
- **Custom fields** per item (API keys, tokens, SSH passphrases, …) — all encrypted
- Passwords encrypted at rest with **AES-256-GCM** using a per-user data key
- **Import / export**: JSON, CSV (browser / Bitwarden compatible) and a
  passphrase-encrypted backup (Argon2id + AES-256-GCM)
- **Per-item TOTP**: store each account's 2FA secret and see the live code (with
  countdown) next to the password, so you can log into that system with password + code
- **TOTP MFA** (Google Authenticator, 1Password, …) with one-time recovery codes
- **Mandatory 2FA**: by default a user must enable TOTP before any session is
  issued — password-only login is impossible (`REQUIRE_MFA`, default on)
- Search, category filters and favorites in a responsive UI
- **10 languages** (简体中文, 繁體中文, English, 日本語, 한국어, Deutsch, Français,
  Português, Español, العربية) with full **RTL** support, plus a light / dark /
  **follow-system** theme — all in the account menu
- **MCP server** exposing vault tools to AI agents over streamable HTTP
- Single-binary deployment — the frontend is embedded with `go:embed`

## Tech stack

| Layer    | Tech                                             |
| -------- | ------------------------------------------------ |
| Backend  | Go 1.26, Gin, GORM, `golang-jwt`, `pquerna/otp`, official MCP Go SDK |
| Database | PostgreSQL 16                                    |
| Frontend | React 18, TypeScript, Vite, TailwindCSS, shadcn/ui (Radix) |
| Tooling  | [mise](https://mise.jdx.dev) (pinned toolchain + tasks), pnpm |

## Directory layout

```
.
├── mise.toml              # pinned toolchain versions + tasks + build env
├── mise.lock              # checksums for the pinned tools
├── backend/
│   ├── main.go            # wiring: routes, CORS, SPA + MCP serving
│   ├── config/            # env loading
│   ├── database/          # GORM connection + migrations
│   ├── models/            # User, VaultItem, RecoveryCode
│   ├── crypto/            # AES-256-GCM, bcrypt, key wrapping
│   ├── middleware/        # scoped JWT auth
│   ├── handlers/          # auth, mfa, vault, mcp
│   └── web/dist/          # embedded frontend build (generated)
└── frontend/
    ├── src/components/ui/ # shadcn/ui primitives
    ├── src/components/    # ItemCard, ItemDialog, SecurityDialog
    ├── src/pages/         # AuthPage, VaultPage
    └── src/lib/           # api client, crypto helpers, password generator
```

## Requirements

Only [mise](https://mise.jdx.dev) is required; it installs Go, Node and pnpm at the
exact pinned versions, and runs every task with a modest memory budget.

```bash
mise install          # install go 1.26.2, node 26.8.2, pnpm 12.4.1
```

A PostgreSQL server and database are also needed:

```bash
mise run db:create    # createdb passbookii (idempotent)
```

## Quick start

```bash
mise install
mise run setup                     # backend modules + frontend deps

cp backend/.env.example backend/.env
# then fill in JWT_SECRET and ENCRYPTION_KEY (see below)

mise run build && mise run run     # or: mise run run (builds then runs)
# → http://localhost:8080
```

`mise run backend` also triggers `mise run frontend` first, so `backend/web/dist`
is always fresh before the binary is compiled.

### Development

Run the two sides separately for hot reload:

```bash
mise run dev:api    # Go API on :8080 (uses the last embedded frontend build)
mise run dev:web    # Vite dev server on :5173, proxies /api → :8080
```

### Useful tasks

| Task                | Purpose                                          |
| ------------------- | ------------------------------------------------ |
| `mise run setup`    | Install backend + frontend dependencies          |
| `mise run frontend` | Build the SPA and copy it to `backend/web/dist`  |
| `mise run backend`  | Compile the single binary (depends on frontend)  |
| `mise run build`    | Frontend + backend                                |
| `mise run run`      | Build and run the production binary              |
| `mise run dev:api` / `dev:web` | Development servers                   |
| `mise run typecheck`| `tsc --noEmit` on the frontend                   |
| `mise run clean`    | Remove build artefacts                           |

## Configuration

`backend/.env` (see `backend/.env.example`):

| Variable         | Required | Description                                              |
| ---------------- | -------- | -------------------------------------------------------- |
| `PORT`           | no       | HTTP port (default `8080`)                               |
| `DATABASE_URL`   | no       | Postgres DSN                                             |
| `JWT_SECRET`     | **yes**  | Signing key for session tokens (`openssl rand -hex 48`)  |
| `ENCRYPTION_KEY` | **yes**  | 32-byte master key, hex or base64 (`openssl rand -hex 32`) |
| `CORS_ORIGIN`    | no       | Allowed dev origin (default `http://localhost:5173`)     |
| `REQUIRE_MFA`    | no       | Require TOTP before login (default `true`)               |

> ⚠️ `ENCRYPTION_KEY` unwraps every user's data key. Losing it makes all stored
> passwords and TOTP secrets unrecoverable; leaking it (together with the
> database) defeats encryption at rest. Back it up out of band.

## Logging into other systems

Each vault item can hold the account's password **and** its TOTP secret. Open the
item card to see the live 2FA code next to the password (with a countdown bar),
copy either value, or use **复制登录信息** to copy `username`, `password` and the
current code in one go — everything needed to sign in to that external service.

## Letting an AI store credentials

The MCP tools are read/write. An agent can persist anything it finds using
**`save_credential`**, which upserts by title so repeated saves update the same
entry instead of duplicating it:

```jsonc
// save_credential arguments
{
  "title": "Stripe",
  "category": "api",
  "password": "sk_live_…",
  "extra": { "account": "acct_1", "webhook_secret": "whsec_…" }
}
```

Everything (password, TOTP secret, custom fields) is encrypted at rest with the
user's data key. `list_items` stays compact so a large vault never floods the
model context; call `get_item` for a single entry's secrets.

## Backup and migration

Use **导入 / 导出** from the account menu:

- **Export JSON / CSV** produces a plaintext file for migration to another tool.
- **Encrypted export** writes `passbookii.backup.json`: the JSON payload sealed
  with AES-256-GCM under a key derived from your passphrase with **Argon2id**
  (salt is stored alongside the ciphertext). Restore it with the same passphrase.
- **Import** accepts any of those files, plus Bitwarden JSON and browser CSV.

> Exported JSON/CSV is unencrypted and contains every secret in your vault — store
> it safely and delete it when no longer needed.

## Security model

- **Master password** → bcrypt hash for authentication.
- **Per-user data key (DEK)** → random 32 bytes, wrapped with `ENCRYPTION_KEY`
  (AES-256-GCM) and stored on the user row.
- **Vault passwords** → AES-256-GCM encrypted with the owner's DEK; the nonce is
  prepended to the ciphertext.
- **Per-item TOTP secrets** → also AES-256-GCM encrypted with the owner's DEK.
  Accepted as a bare Base32 secret or an `otpauth://` URI; the current code is
  computed in the browser (Web Crypto HMAC) and never leaves the device except
  when requested.
- **Custom fields** → serialised as JSON and encrypted with the owner's DEK into
  `cipher_extra`.
- **TOTP secrets** → encrypted with `ENCRYPTION_KEY`; recovery codes stored as
  bcrypt hashes and consumed on use.
- **Sessions** → HS256 JWTs. Access tokens carry `scope=access`; the token issued
  between the password and MFA steps carries `scope=mfa` (5 min) and is rejected
  by the normal auth middleware. When `REQUIRE_MFA` is on and a user has no TOTP
  yet, login/register return a `scope=enroll` token (15 min) that **only** allows
  TOTP enrolment and cannot read the vault.

## Mandatory two-factor authentication

`REQUIRE_MFA=true` (the default) means a password alone never yields a session:

- `POST /auth/login` returns one of `{token, user}`, `{mfa_required, mfa_token}`
  (enrolled) or `{mfa_enrollment_required, enroll_token}` (not enrolled).
- A user who has not enrolled must call `POST /auth/mfa/enroll/setup` then
  `POST /auth/mfa/enroll/confirm` with the `enroll_token`; confirm returns the
  session plus recovery codes.
- The `enroll` and `mfa` scoped tokens are rejected by every vault/transfer/
  MCP endpoint, so they cannot be used to bypass 2FA.

Set `REQUIRE_MFA=false` to make TOTP optional (then login returns a session
immediately and users can enrol later from **安全设置**).

## API

Base path `/api`. Authenticated routes need `Authorization: Bearer <token>`.

Errors are **language-neutral**: every failure returns `{"error": "<code>"}` with a
stable code such as `invalid_credentials`, `rate_limited`, `invalid_code`,
`item_not_found` or `decrypt_failed`. The frontend maps codes to localized text,
so the API never hard-codes user-facing language.

### Auth

| Method | Path                 | Auth | Description                              |
| ------ | -------------------- | ---- | ---------------------------------------- |
| POST   | `/auth/register`     | –    | Create account; returns `{token, user}` or `{mfa_enrollment_required, enroll_token}` |
| POST   | `/auth/login`        | –    | Returns `{token, user}`, `{mfa_required, mfa_token}` or `{mfa_enrollment_required, enroll_token}` |
| POST   | `/auth/mfa/verify`   | –    | Exchange `mfa_token` + code for a session |
| POST   | `/auth/mfa/enroll/setup`   | – | Start TOTP enrolment with an `enroll_token` |
| POST   | `/auth/mfa/enroll/confirm` | – | Finish enrolment, returns session + recovery codes |
| GET    | `/auth/me`           | ✓    | Current user                             |
| POST   | `/auth/token`        | ✓    | Long-lived (90 d) token for CLI/MCP      |

### MFA

| Method | Path                     | Description                             |
| ------ | ------------------------ | --------------------------------------- |
| GET    | `/auth/mfa/status`       | `{enabled}`                             |
| POST   | `/auth/mfa/setup`        | New secret + `qr_code` (data URL)       |
| POST   | `/auth/mfa/enable`       | Confirm code, returns recovery codes    |
| POST   | `/auth/mfa/disable`      | Disable with account password           |
| POST   | `/auth/mfa/recovery-codes` | Regenerate codes after a valid code   |

### Vault

| Method | Path          | Description                       |
| ------ | ------------- | --------------------------------- |
| GET    | `/items`      | List (query: `q`, `category`, `favorite`) |
| POST   | `/items`      | Create                            |
| PUT    | `/items/:id`  | Update                            |
| DELETE | `/items/:id`  | Delete                            |

Item payloads accept an optional `totp` field — a Base32 secret or an
`otpauth://` URI — and an optional `extra` object of additional secret fields.
On update, an empty string clears the stored TOTP and an empty `extra` object
clears the custom fields. Responses return `password`, `totp` and `extra`
decrypted for the authenticated owner.

## Internationalization

UI strings live in `frontend/src/i18n/locales/*.ts` under **semantic keys**
(`auth.signIn`, `item.copyUrl`, `category.api`, `err.invalid_code`, …). The
provider picks the language from `localStorage`, else the browser, and the
account menu switches it; the document `lang`/`dir` attributes follow, so RTL
languages (Arabic) flip the whole layout. Backend error codes are translated by
the same table (`err.<code>`), so adding a language is one file plus one entry
in `i18n/types.ts`.

### Transfer

| Method | Path      | Description                                              |
| ------ | --------- | -------------------------------------------------------- |
| POST   | `/export` | Body `{format}` = `json` \| `csv` \| `encrypted` (+ `passphrase`). Returns `{filename, mime, count, content}` |
| POST   | `/import` | Body `{format, content, passphrase?}`. Returns `{imported, total}` |

Export formats:

- `json` — Passbookii schema (`{application, version, exported_at, items[]}`),
  **plaintext** (contains passwords, TOTP secrets and custom fields).
- `csv` — `folder,name,username,password,url,notes,totp,extra` (
  Bitwarden-compatible, with an extra `extra` JSON column for lossless round-trips).
- `encrypted` — the JSON above encrypted under a passphrase, returned as base64.

Import accepts Passbookii JSON, bare JSON arrays, **Bitwarden JSON** (`login`,
`fields`, `uris`), generic CSV and browser CSV (`name,url,username,password`).
Unrecognised CSV columns are kept as custom fields. Format `auto` detects
JSON vs CSV. Encrypted backups need `format:"encrypted"` and a `passphrase`.

## MCP server

The vault is exposed as a **Model Context Protocol** server over streamable HTTP at
`POST /api/mcp`, authenticated with the same Bearer token.

### Tools

| Tool                | Read-only | Description                                      |
| ------------------- | --------- | ------------------------------------------------ |
| `list_items`        | ✓         | Compact paginated summaries (no secrets/notes); filter by query/category/favorite |
| `get_item`          | ✓         | Fetch one credential **including password, TOTP secret and custom fields** |
| `get_totp_code`     | ✓         | Current TOTP code + seconds remaining for an item |
| `create_item`       |           | Create a credential (password + optional TOTP/extra) |
| `update_item`       |           | Update fields of a credential                    |
| `save_credential`   |           | **Upsert by title** — best tool for an agent to persistently store credentials and secrets |
| `delete_item`       |           | Permanently delete a credential                  |
| `generate_password` | ✓         | Generate a strong random password                |
| `list_categories`   | ✓         | Categories with item counts                      |

### Connecting from pi

1. In the app open **安全设置 → MCP 接入** and click **生成访问令牌**.
2. Copy the generated config into `~/.pi/agent/mcp.json` or `.pi/mcp.json`:

```json
{
  "mcpServers": {
    "passbookii": {
      "url": "http://localhost:8080/api/mcp",
      "headers": { "Authorization": "Bearer <token>" },
      "exposure": "deferred"
    }
  }
}
```

3. Run `/reload` (or start a new session) in pi. Tools appear as
   `mcp__passbookii__<tool>`.

### MCP security notes

- The endpoint is **stateless**: every request re-authenticates and is bound to the
  token's user, so a session id can never be reused across users.
- `get_item` returns decrypted passwords. Use the `hidden`/`toolExposure` settings in
  pi to control which tools the model may call, e.g. hide `delete_item` and
  `get_item`.
- API tokens are long-lived; treat them like passwords and revoke them by changing
  `JWT_SECRET` (invalidates all tokens) or by disabling MFA/shortening the lifetime.

## Database schema

- `users` — id, email, name, password_hash, wrapped_dek, totp_secret, totp_enabled
- `vault_items` — id, user_id, title, username, url, notes, category, favorite, cipher_password, cipher_totp, cipher_extra
- `recovery_codes` — id, user_id, code_hash, used

Migrations run automatically on startup via GORM `AutoMigrate`.

## Notes & limitations

- Token revocation is not per-token; rotating `JWT_SECRET` invalidates all tokens.
- Rate limiting / brute-force protection is not included — put the app behind a
  reverse proxy with TLS and rate limits for public deployments.
- The database probe showed Postgres may emit a transient
  `cached plan must not change result type` on the first query after a schema
  migration; a retry succeeds.
