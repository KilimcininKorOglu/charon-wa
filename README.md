# Charon

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/brand/logo-dark.svg">
  <img src="docs/brand/logo-light.svg" alt="Charon logo: a hooded ferryman in a boat, inside a speech bubble" width="320">
</picture>

**WhatsApp Multi-Instance Automation API**

Charon is a self-hosted REST API and web UI that runs many WhatsApp accounts from one server. It is written in Go and uses [whatsmeow](https://github.com/tulir/whatsmeow) and PostgreSQL.

Charon sends and receives messages in real time, warms up new numbers, and sends queued messages with a separate outbox worker. The web UI is a React app with a cyberpunk theme.

---

## Table of Contents

- [Key Features](#key-features)
- [Tech Stack](#tech-stack)
- [Getting Started](#getting-started)
- [Health Check](#health-check)
- [Authentication](#authentication)
- [Docker Development](#docker-development)
  - [Local Development](#local-development)
  - [Production (Coolify)](#production-coolify)
- [Web UI](#web-ui)
- [HTTP Caching](#http-caching)
- [Environment Variables](#environment-variables)
- [Deployment](#deployment)
- [User Profile API](#user-profile-api)
- [Instance Management API](#instance-management-api)
- [Messaging API](#messaging-api)
- [Group Messaging API](#group-messaging-api)
- [File Manager API](#file-manager-api)
- [System Identity API](#system-identity-api)
- [Warming System API](#warming-system-api)
- [Worker Config API](#worker-config-api)
- [Outbox REST API](#outbox-rest-api)
- [WebSocket Events](#websocket-events)
- [Webhook Integration](#webhook-integration)
- [Admin API](#admin-api)
- [API Key Management](#api-key-management)
- [Contacts API](#contacts-api)
- [Pagination](#pagination)
- [API Reference](#api-reference)
- [Version Management](#version-management)
- [License](#license)
- [Disclaimer](#disclaimer)

---

## Key Features

### Authentication and Instance Management

- Multi-instance management for multiple WhatsApp numbers simultaneously
- QR Code authentication for device pairing
- Persistent sessions stored in PostgreSQL, survive restarts
- Auto-reconnect after server restart with staggered delays
- Instance reusability: logged out instances can re-scan QR without recreation
- Instance availability control via `used` flag and `description` field
- Graceful logout with complete cleanup (device store + session memory)
- Circle-based grouping to organize instances by category
- Per-instance status refresh via REST API

### Messaging

- Send text messages by instance ID or by phone number
- Send media (image, video, document, audio) from URL or file upload
- Group messaging by instance ID or by phone number
- Recipient number validation before sending
- Human-like typing simulation with variable speed, composing/paused presence, and random delays
- Real-time incoming message listener via WebSocket per instance

### WhatsApp Warming System

- **Two simulation modes:**
  - **AI Mode (Human vs Bot)** -- Automated natural interaction using Google Gemini AI
  - **Script Mode** -- Pre-defined conversation scripts with Spintax support for variety
- Bidirectional communication: Actor A and Actor B automatic message exchange
- Simulation mode for dry-run testing without sending real messages
- Real message mode with typing simulation
- Auto-pause on errors when instances disconnect
- Dynamic variables: `{TIME_GREETING}`, `{DAY_NAME}`, `{DATE}` for contextual messages
- Randomized interval control between messages (min/max seconds)
- Real-time monitoring via WebSocket events
- Drag-and-drop script line reordering
- AI-powered script line generation

### Real-time Features (WebSocket)

- Global WebSocket (`/ws`) for QR events, status changes, and system notifications
- Instance-specific WebSocket (`/api/listen/:instanceId`) for incoming messages
- Warming events: real-time status updates (SUCCESS / FAILED / FINISHED / PAUSED)
- Ping-based keep-alive every 5 minutes
- Auto-cleanup of ghost connections after 15-minute timeout
- Configurable incoming message broadcast via environment variable

### Device and Presence

- Random device identity (OS + hex ID) per instance for privacy
- Presence heartbeat ("active now" status) every 5 minutes
- Real-time status tracking: `online`, `disconnected`, `logged_out`

### Worker Blast Outbox System

- Standalone worker process as a separate binary
- Multi-application support: one worker handles multiple applications sequentially
- Sequential FIFO queuing by `insertDateTime`
- Atomic message claiming with `FOR UPDATE SKIP LOCKED`
- Stale claim recovery: a reaper runs every 60 seconds and returns messages stuck in `processing` for over 10 minutes back to `pending`
- Wildcard support (`*`) to process all applications
- Dynamic configuration with auto-reload every 30 seconds
- Interruptible sleep for graceful shutdown
- Circle-based routing to specific instance groups
- Webhook integration for optional status callbacks
- Auto-migration of database schema on startup

**Configuration modes:**

| Mode               | Value                     | Behavior                 |
|:-------------------|:--------------------------|:-------------------------|
| Single Application | `application = "App1"`    | Dedicated worker for one |
| Multi-Application  | `application = "A, B, C"` | Sequential processing    |
| Wildcard           | `application = "*"`       | Process all pending      |

**Processing cycle:**

1. Worker polls database for pending messages (`status = 0`)
2. Atomically claims one message (`status = 3`)
3. Fetches the instances of the configured circle that the config owner has access to
4. Sends message via WhatsApp API
5. Updates status to success (`1`) or failed (`2`), or returns the message to pending (`0`) when the API is unavailable or no instance of the circle is connected
6. Sleeps for configured interval (with random jitter if `interval_max` set)
7. Repeats

### API Key Authentication

- API key system for external application integrations
- Keys are SHA-256 hashed in database (raw key shown once on creation)
- Per-key application scope locking (optional)
- Key management via session-cookie-protected endpoints
- Last-used tracking for audit purposes

---

## Tech Stack

| Component | Technology                                                   |
|:----------|:-------------------------------------------------------------|
| Language  | Go 1.27.5+                                                   |
| Framework | [Echo v4](https://echo.labstack.com/)                        |
| WhatsApp  | [whatsmeow](https://github.com/tulir/whatsmeow)              |
| Database  | PostgreSQL 13+                                               |
| WebSocket | [Gorilla WebSocket](https://github.com/gorilla/websocket)    |
| AI        | Google Gemini API                                            |
| Frontend  | React 19 + Vite 8 + TypeScript + TailwindCSS v4 + Zustand v5 |
| Container | Docker / Docker Compose                                      |

---

## Getting Started

### Prerequisites

- Go 1.27.5 or later
- Node.js 22+ and npm (for frontend)
- PostgreSQL 13 or later (the schema calls `gen_random_uuid()`, which is only built in from 13 onward)
- Make (build tool)
- Docker and Docker Compose
- Zig (`brew install zig`) — required by `make dev-build`, `make build-linux`, `make build-darwin` and `make build-all`, because the API binary needs a C toolchain for CGO

### Build

All build operations go through the Makefile:

```bash
# Build both API server and worker
make build

# Build frontend
cd web && npm install && npm run build

# Run backend tests (always uncached, -count=1)
make test

# Lint (format + vet)
make lint

# Clean build artifacts
make clean

# Cross-compile the Linux binaries the local dev containers run
make dev-build
```

`make lint` runs `go fmt ./...` and `go vet ./...` across the module.

### Run

```bash
# Copy and configure environment
cp .env.example .env
# Edit .env with your settings

# Start API server
./bin/charon

# Start worker (separate terminal)
./bin/worker
```

On first startup, if no admin user exists in the database, Charon automatically creates a default admin account with credentials `admin` / `admin123`. Change the password immediately after first login.

---

## Health Check

```http
GET /health
```

Returns `200 OK` when all dependencies are reachable, `503` otherwise. The response body summarises the state of the app database, the whatsmeow database, and the outbox database. All probes share one 3-second timeout, so the endpoint fails fast under overload — use it as your readiness/liveness probe.

`GET /` serves the web UI to a browser and to the link previews of chat apps. Any other client that does not send `Accept: text/html` still gets the health check there, so existing monitors keep working.

---

## Authentication

Charon uses **server-side sessions with httpOnly cookies** for user/UI authentication. API keys are available for external integrations.

### Roles

| Role     | Description                                                                       |
|:---------|:----------------------------------------------------------------------------------|
| `admin`  | Full access to all resources and admin endpoints                                  |
| `user`   | Standard access, scoped to the instances assigned in the `user_instances` table   |
| `viewer` | Read-only, and shut out of every instance-scoped and phone-number-scoped endpoint |

The `viewer` role is stricter than a plain write block. `RequireInstanceAccess()` and `RequirePhoneNumberAccess()` reject viewers before the permission lookup, so a viewer receives 403 even on read-only routes such as `GET /api/status/:instanceId`, `GET /api/contacts/:instanceId`, and `GET /api/groups/:instanceId`. Viewers can still call the endpoints that are not instance-scoped: `GET /api/instances`, their own profile, and the warming, blast-outbox, and outbox read endpoints. Writes on warming, blast-outbox, and API keys are additionally gated by `RequireRole("admin", "user")`.

### Session Flow

1. **Login** with username/password (user accounts are created by admins via `POST /api/admin/users`)
2. The server creates a DB-backed session and sets an HttpOnly, Secure, SameSite=Strict `session` cookie
3. The browser sends the cookie automatically on all subsequent requests — no `Authorization` header needed
4. Sessions use **sliding expiry** (7 days default, extended on each request) capped by a **30-day absolute deadline** — even continuously used sessions must re-authenticate at least every 30 days
5. Session touch DB writes are debounced per-session (max once every 5 minutes) to avoid DB contention under chatty clients
6. Admin role change or user deactivation triggers instant session revocation across all devices

### Login

```http
POST /login
Content-Type: application/json
```

```json
{
  "username": "johndoe",
  "password": "securePassword123"
}
```

**Response** (cookie set by server):

```json
{
  "success": true,
  "message": "Login successful",
  "data": {
    "user": {
      "id": 1,
      "username": "johndoe",
      "role": "user",
      "is_active": true
    }
  }
}
```

After login, the browser stores the `session` cookie and sends it automatically. Non-browser clients should enable cookie jar support (axios: `withCredentials: true`; curl: `-c cookies.txt -b cookies.txt`).

### Logout

```http
POST /logout
```

Destroys the session server-side and clears the cookie. No body required — the `session` cookie identifies the session to destroy. Available on a public route so expired sessions can still log out cleanly. Rate-limited with the same policy as `/login` to prevent credential-stuffing probes.

### Account Lockout

Five consecutive failed logins lock the account for 15 minutes (`failed_login_count` + `locked_until` columns on the users table). Successful login resets the counter.

---

## Docker Development

Two separate Docker Compose files are provided:

### Local Development

The host compiles the Go binaries and the containers only run them. Build first, then start the stack:

```bash
# Cross-compile bin/charon_linux_arm64 and bin/worker_linux_arm64 (needs zig)
make dev-build

# Start all services (PostgreSQL + API + Worker + Web)
docker compose -f docker-compose.local.yml up -d

# View logs
docker compose -f docker-compose.local.yml logs -f

# Rebuild after a Go change, then restart api and worker
make dev

# Stop
docker compose -f docker-compose.local.yml down
```

| Service    | Host Port | Container Port | Description                                        |
|:-----------|:----------|:---------------|:---------------------------------------------------|
| `postgres` | 8322      | 5432           | PostgreSQL database                                |
| `api`      | 8320      | 2121           | Go API server (alpine, runs the host-built binary) |
| `worker`   | --        | --             | Blast outbox worker                                |
| `web`      | 8321      | 5173           | Vite dev server (React UI)                         |

Open the UI at `http://localhost:8321`. The Vite dev server proxies `/api`, `/ws`, and `/uploads` to `api:2121` over the compose network, so the browser only talks to port 8321. `CORS_ALLOW_ORIGINS` must list that origin, because the WebSocket `CheckOrigin` reuses the same list.

Container ports are unchanged: the API still listens on `PORT=2121` and PostgreSQL on 5432. Only the published host ports differ, so the stack does not collide with other local projects.

The `api` and `worker` services run on `alpine:3.21` and mount `./bin` read-only. They contain no Go toolchain, module cache or build cache. PostgreSQL data, uploads and the web `node_modules` bind-mount to `docker-data/`. Both services read `.env.docker`.

### Production (Coolify)

```bash
# docker-compose.yml is designed for Coolify deployment
# Services: db-init (one-shot) + api + worker
# PostgreSQL is managed separately in Coolify
# Environment variables are set via Coolify UI
# Traefik proxy handles domain routing and SSL
```

| Service   | Description                                        |
|:----------|:---------------------------------------------------|
| `db-init` | One-shot container that creates required databases |
| `api`     | Production API server (built from Dockerfile)      |
| `worker`  | Blast outbox worker (compiled binary, same image)  |

---

## Web UI

A cyberpunk-themed dark web interface built with React 19, Vite 8, TypeScript, TailwindCSS v4, Zustand v5, Lucide React, and React Hot Toast.

### Pages

| Page        | Description                                                   |
|:------------|:--------------------------------------------------------------|
| Dashboard   | Admin stats + live WebSocket event feed                       |
| Instances   | CRUD, QR scan, detail panel (edit, device info, webhook)      |
| Messages    | By-instance and by-phone modes, contacts/groups tabs, media   |
| Contacts    | Paginated table, detail panel, mutual groups, XLSX/CSV export |
| Files       | Upload browser, breadcrumbs, preview, admin delete            |
| Warming     | Rooms (play/pause/stop), scripts, templates, logs             |
| Blast       | Worker config CRUD with circle/app selectors                  |
| Outbox      | Message queue monitoring with filters and detail panel        |
| Admin Users | User management, role change, instance assignment             |
| Profile     | Edit name, password, avatar upload, API key management        |
| System      | Company identity and logo uploads                             |

### Build Frontend

```bash
cd web
npm install
npm run build
```

The built frontend is served as static files from the Go binary (`web/dist/`).

---

## HTTP Caching

Every response carries a `Cache-Control` header. The class is chosen by request path:

| Path                                                 | Cache-Control                         | ETag                                            |
|:-----------------------------------------------------|:--------------------------------------|:------------------------------------------------|
| `/assets/*`                                          | `public, max-age=31536000, immutable` | none (Vite puts a content hash in the filename) |
| Favicons, touch icon, `/og-image.png`, `/robots.txt` | `public, max-age=3600`                | weak                                            |
| SPA shell (every other path)                         | `public, max-age=300`                 | weak                                            |
| `/uploads/*`                                         | `private, no-cache`                   | none, revalidates on `Last-Modified`            |
| `/`, `/health`, `/ws`, `/login`, `/logout`, `/api/*` | `no-store`                            | none (`/` has a weak one when it serves the UI) |

A request that is not `GET` or `HEAD` always gets `no-store`. So does every answer with an error status (400 and above), for any path.

ETags are **weak**: `W/"mtime-size"` for a file, and a content hash for the SPA shell, because the server writes its own address into that page. The gzip middleware re-encodes the body after the handler runs, so a strong ETag across the gzip and identity variants would violate RFC 7232. `Vary: Accept-Encoding` is set by the gzip middleware.

Conditional requests are answered by `http.ServeContent`: `If-None-Match` (comma-separated lists, `*`, and `W/` validators) and, for files, `If-Modified-Since` return `304 Not Modified`. Static trees answer `HEAD` as well as `GET`.

---

## Environment Variables

Configure these in your `.env` file.

### Core Configuration

| Variable              | Description                                                                                                   | Default | Example                                                      |
|:----------------------|:--------------------------------------------------------------------------------------------------------------|:--------|:-------------------------------------------------------------|
| `DATABASE_URL`        | PostgreSQL URL for whatsmeow session storage (recommend `?sslmode=require` in production)                     | --      | `postgres://user:pass@localhost:5432/db?sslmode=require`     |
| `APP_DATABASE_URL`    | PostgreSQL URL for application data                                                                           | --      | `postgres://user:pass@localhost:5432/app?sslmode=require`    |
| `OUTBOX_DATABASE_URL` | PostgreSQL URL for outbox (optional)                                                                          | --      | `postgres://user:pass@localhost:5432/outbox?sslmode=require` |
| `PORT`                | Server listening port                                                                                         | `2121`  | `3000`                                                       |
| `BASEURL`             | Public host/IP of the server (without protocol). Link previews load the picture of the web UI from it         | --      | `127.0.0.1`                                                  |
| `CORS_ALLOW_ORIGINS`  | Comma-separated allowed origins (required). **Wildcards `*` and scheme-less entries are rejected on startup** | --      | `http://localhost:3000,https://app.example.com`              |
| `BEHIND_PROXY`        | Enable `X-Real-IP` extraction behind reverse proxy                                                            | `false` | `true`                                                       |

### Features

| Variable                               | Description                                                                           | Default | Example |
|:---------------------------------------|:--------------------------------------------------------------------------------------|:--------|:--------|
| `CHARON_ENABLE_WEBSOCKET_INCOMING_MSG` | Enable incoming message WebSocket broadcast                                           | `false` | `true`  |
| `CHARON_ENABLE_WEBHOOK`                | Enable global incoming message webhooks                                               | `false` | `true`  |
| `CHARON_TYPING_DELAY_MIN`              | Minimum typing simulation delay (seconds)                                             | `1`     | `2`     |
| `CHARON_TYPING_DELAY_MAX`              | Maximum typing simulation delay (seconds)                                             | `3`     | `5`     |
| `PHONE_DEFAULT_REGION`                 | Default region (ISO 3166-1 alpha-2) for numbers typed without a country code          | --      | `TR`    |
| `PHONE_COUNTRY_CODE`                   | **Deprecated.** Calling code, mapped to a region when `PHONE_DEFAULT_REGION` is empty | --      | `90`    |
| `SKIP_WHATSAPP_REGISTRATION_CHECK`     | Skip the `IsOnWhatsApp` check before sending                                          | `false` | `true`  |
| `ALLOW_9_DIGIT_PHONE_NUMBER`           | **Deprecated.** Alias of `SKIP_WHATSAPP_REGISTRATION_CHECK`                           | `false` | `true`  |

### Session Configuration

| Variable         | Description                                                     | Default | Example |
|:-----------------|:----------------------------------------------------------------|:--------|:--------|
| `SESSION_EXPIRY` | Session validity duration (sliding, extended per request)       | `168h`  | `720h`  |
| `COOKIE_SECURE`  | Set `Secure` flag on session cookie (disable for localhost dev) | `true`  | `false` |

### Avatar Upload Configuration

| Variable               | Description                        | Default                 | Example         |
|:-----------------------|:-----------------------------------|:------------------------|:----------------|
| `UPLOAD_DIR`           | Base directory for uploaded files  | `./uploads`             | `/data/uploads` |
| `MAX_AVATAR_SIZE_MB`   | Maximum avatar file size (MB)      | `1`                     | `2`             |
| `ALLOWED_AVATAR_TYPES` | Comma-separated allowed extensions | `jpg,jpeg,png,webp,ico` | `jpg,png`       |

Avatar output format is always WebP (hardcoded in `GenerateSecureFilename`).

### Phone Number Format

Every phone number is parsed and validated with Google libphonenumber
(`github.com/nyaruka/phonenumbers/v2` on the backend, `libphonenumber-js/max` in
the frontend), against the numbering plan of the country it belongs to. Every
country works; `PHONE_DEFAULT_REGION` only decides how a number typed without a
country code is read.

Numbers are stored and compared as **bare E.164 digits with no leading `+`**,
which is the shape a WhatsApp JID carries.

| Input (with `PHONE_DEFAULT_REGION=TR`) | Result         | Why                                                                 |
|:---------------------------------------|:---------------|:--------------------------------------------------------------------|
| `0555 123 45 67`                       | `905551234567` | National number of the default region                               |
| `5551234567`                           | `905551234567` | Same, without the trunk prefix                                      |
| `+1 202 555 0134`                      | `12025550134`  | `+` means international, whatever the region is                     |
| `0090 555 123 45 67`                   | `905551234567` | `00` is the international prefix                                    |
| `628123456789`                         | `628123456789` | A bare run of 11+ digits is retried as international                |
| `2025550134`                           | rejected       | Not a valid Turkish number, and too short to retry as international |

If `PHONE_DEFAULT_REGION` is empty, every number must be in full international
format with a leading `+`.

`GET /api/system/phone-config` returns `{"defaultRegion":"TR"}` so the frontend
validates exactly as the backend does.

**Both binaries read these variables.** The worker normalises destinations
itself, so `PHONE_DEFAULT_REGION` must be set on the worker service too.

#### Changing the default country without a restart

`PHONE_DEFAULT_REGION` is the startup value. An admin can change it afterwards
on the System Settings page, which calls `POST /api/system/phone-config` with
`{"default_region":"TR"}`. The value is stored under the `phone_config` key in
`system_settings` and wins over the environment variable on the next startup.
The API applies it immediately; the worker picks it up on its next
configuration reload, within 30 seconds.

A user can override the country for themselves on their profile page, which
sends `phone_default_region` to `PUT /api/me`. An empty value clears the
override and the user follows the system value again.

**The per-user value is a form preference only.** The parser always uses the
system value, because a phone field sends the full international number in every
case. The two settings therefore cannot drift apart: the user's country only
decides how a number typed without a country code is read in the browser.

### Phone Number Backfill

On first startup after this change the API rewrites stored numbers into their
canonical form, once: `instances.phone_number`,
`warming_rooms.whitelisted_number` and pending `outbox.destination` rows.

- It claims the run with the `phone_backfill_v1` key in `system_settings`, so
  several replicas cannot run it twice. Delete that row to run it again.
- Old and new values are recorded in `phone_backfill_backup_v1`; see
  [docs/DR.md](docs/DR.md) for the rollback statements.
- Values that do not parse as a phone number (a LID, a group id) are left
  untouched and logged.
- Only pending outbox rows are touched. A sent or failed row is an audit record.

### Rate Limiting

| Variable                    | Description                     | Default | Example |
|:----------------------------|:--------------------------------|:--------|:--------|
| `RATE_LIMIT_PER_SECOND`     | API requests allowed per second | `10`    | `20`    |
| `RATE_LIMIT_BURST`          | Max burst of requests           | `10`    | `20`    |
| `RATE_LIMIT_WINDOW_MINUTES` | Rate limit expiration window    | `3`     | `5`     |

### File Upload Limits (MB)

| Variable                    | Description              | Default | Example |
|:----------------------------|:-------------------------|:--------|:--------|
| `MAX_FILE_SIZE_IMAGE_MB`    | Max image upload size    | `5`     | `10`    |
| `MAX_FILE_SIZE_VIDEO_MB`    | Max video upload size    | `16`    | `32`    |
| `MAX_FILE_SIZE_AUDIO_MB`    | Max audio upload size    | `16`    | `32`    |
| `MAX_FILE_SIZE_DOCUMENT_MB` | Max document upload size | `100`   | `200`   |

### Warming System

| Variable                          | Description                             | Default | Example |
|:----------------------------------|:----------------------------------------|:--------|:--------|
| `WARMING_WORKER_ENABLED`          | Enable conversation simulation          | `false` | `true`  |
| `WARMING_WORKER_INTERVAL_SECONDS` | Interval between worker checks          | `5`     | `10`    |
| `WARMING_AUTO_REPLY_ENABLED`      | Enable AI/Auto-reply in warming rooms   | `false` | `true`  |
| `WARMING_AUTO_REPLY_COOLDOWN`     | Cooldown between auto-replies (seconds) | `60`    | `10`    |

Reply delays (`replyDelayMin` / `replyDelayMax`) are per-room settings configured via the Room create/update API, not environment variables. Defaults: 10 / 60 seconds.

### AI Configuration (Gemini)

| Variable                        | Description                      | Default               | Example      |
|:--------------------------------|:---------------------------------|:----------------------|:-------------|
| `AI_ENABLED`                    | Enable AI-powered features       | `false`               | `true`       |
| `AI_DEFAULT_PROVIDER`           | AI provider                      | `gemini`              | `openai`     |
| `GEMINI_API_KEY`                | Google Gemini API Key            | --                    | `AIzaSy...`  |
| `GEMINI_DEFAULT_MODEL`          | Default Gemini model             | `gemini-flash-latest` | `gemini-pro` |
| `AI_CONVERSATION_HISTORY_LIMIT` | Previous messages for context    | `10`                  | `20`         |
| `AI_DEFAULT_TEMPERATURE`        | Response randomness (0.0 to 2.0) | `0.7`                 | `0.5`        |
| `AI_DEFAULT_MAX_TOKENS`         | Max tokens for AI response       | `150`                 | `300`        |

### Worker Blast Outbox

| Variable             | Description                                          | Default                 | Example                   |
|:---------------------|:-----------------------------------------------------|:------------------------|:--------------------------|
| `OUTBOX_API_BASEURL` | Base URL of the main API (worker calls it)           | `http://localhost:2121` | `https://api.example.com` |
| `WORKER_API_KEY`     | API key used by the worker on the `X-API-Key` header | --                      | `hwa_...` (32 hex chars)  |

The worker runs as a standalone binary and communicates with the main API to send messages. Authentication is API-key based: create an API key in the web UI (Profile → API Keys → Generate), then set `WORKER_API_KEY=hwa_...` in the worker's environment. The worker reads configurations from `APP_DATABASE_URL` and processes messages from `OUTBOX_DATABASE_URL` (falls back to `APP_DATABASE_URL` if not set). The worker can run on a separate host — only `APP_DATABASE_URL`, `OUTBOX_DATABASE_URL`, `OUTBOX_API_BASEURL`, and `WORKER_API_KEY` are required.

### Resource Limits

| Variable                    | Description                               | Default | Example |
|:----------------------------|:------------------------------------------|:--------|:--------|
| `MAX_INSTANCES_PER_USER`    | Max WhatsApp instances per non-admin user | `10`    | `20`    |
| `OUTBOX_MAX_DAILY_PER_USER` | Max outbox messages per user per day      | `10000` | `50000` |

---

## Deployment

### Docker Production Build

The production image uses a 3-stage build (Node frontend + Go backend + Debian runtime). The image contains both the API server binary and the worker binary, but `CMD` only starts the API server. Run the worker as a separate container from the same image.

```bash
# Build production image
docker build -t charon:latest .

# Run API server
docker run -d --name charon-api \
  --env-file .env \
  -p 2121:2121 \
  charon:latest

# Run worker (same image, different entrypoint)
docker run -d --name charon-worker \
  --env-file .env \
  charon:latest ./worker
```

### Cross-compilation

```bash
# Using Makefile (requires zig for CGO cross-compilation)
make build-all
```

**Note:** Windows cross-compile is currently broken with Go 1.26+ and zig (0.14–0.15): Go passes a `-tsaware` linker flag unsupported by zig. CI builds Linux only (amd64 + arm64). Release binaries for all platforms are produced by `goreleaser-cross` on tag pushes matching `v*`.

### Release archives

A release archive contains both binaries and the built web UI. Start `charon` from the extracted directory, because it reads `web/dist` and writes `uploads` relative to the working directory.

### Auto-migration

The application automatically updates the database schema on startup:

- Creates missing tables
- Adds missing columns
- Expands column types (e.g., VARCHAR to TEXT)
- Preserves existing data and custom columns

No manual migration commands are needed.

---

## User Profile API

Authenticated user management endpoints (requires session cookie):

| Method | Endpoint           | Description                             |
|:-------|:-------------------|:----------------------------------------|
| GET    | `/api/me`          | Get current user profile                |
| PUT    | `/api/me`          | Update profile (name, avatar)           |
| PUT    | `/api/me/password` | Change password (destroys all sessions) |
| POST   | `/logout`          | Logout (public route, destroys session) |
| POST   | `/api/me/avatar`   | Upload avatar image                     |

---

## Instance Management API

WhatsApp instance lifecycle endpoints (requires session cookie + instance access):

| Method | Endpoint                       | Description                                                             |
|:-------|:-------------------------------|:------------------------------------------------------------------------|
| POST   | `/api/login`                   | Create new WhatsApp instance (legacy path — unrelated to `/login` auth) |
| GET    | `/api/instances`               | List all instances (role-filtered)                                      |
| PATCH  | `/api/instances/:instanceId`   | Update instance fields                                                  |
| DELETE | `/api/instances/:instanceId`   | Delete instance                                                         |
| GET    | `/api/qr/:instanceId`          | Get QR code for pairing                                                 |
| DELETE | `/api/qr-cancel/:instanceId`   | Cancel QR code generation                                               |
| GET    | `/api/status/:instanceId`      | Get instance connection status                                          |
| POST   | `/api/logout/:instanceId`      | Logout WhatsApp session                                                 |
| GET    | `/api/info-device/:instanceId` | Get device info (JID, phone, platform)                                  |

### Create Instance

```http
POST /api/login
Cookie: session={session_cookie}
Content-Type: application/json
```

```json
{
  "circle": "production"
}
```

The `circle` field is required and used for instance grouping. After creation, call `GET /api/qr/:instanceId` to retrieve the QR code for WhatsApp pairing.

### Update Instance

```http
PATCH /api/instances/:instanceId
Cookie: session={session_cookie}
Content-Type: application/json
```

```json
{
  "used": true,
  "description": "Marketing line A",
  "circle": "marketing"
}
```

All fields are optional. At least one must be provided.

---

## Messaging API

Send messages via instance ID or phone number (requires session cookie):

### By Instance ID

| Method | Endpoint                          | Description                    |
|:-------|:----------------------------------|:-------------------------------|
| POST   | `/api/send/:instanceId`           | Send text message              |
| POST   | `/api/send/:instanceId/media`     | Send media file (upload)       |
| POST   | `/api/send/:instanceId/media-url` | Send media from URL            |
| POST   | `/api/check/:instanceId`          | Check if number is on WhatsApp |

### By Phone Number

Routes resolve the phone number to an instance, then check user access:

| Method | Endpoint                                 | Description              |
|:-------|:-----------------------------------------|:-------------------------|
| POST   | `/api/by-number/:phoneNumber`            | Send text message        |
| POST   | `/api/by-number/:phoneNumber/media-url`  | Send media from URL      |
| POST   | `/api/by-number/:phoneNumber/media-file` | Send media file (upload) |

### Send Text Message

```http
POST /api/send/:instanceId
Cookie: session={session_cookie}
Content-Type: application/json
```

```json
{
  "to": "905xxxxxxxxx",
  "message": "Hello from Charon!"
}
```

### Send Media from URL

```http
POST /api/send/:instanceId/media-url
Cookie: session={session_cookie}
Content-Type: application/json
```

```json
{
  "to": "905xxxxxxxxx",
  "mediaUrl": "https://example.com/image.jpg",
  "caption": "Check this out",
  "mediaType": "image"
}
```

`mediaType` is optional (auto-detected from URL). Valid values: `image`, `video`, `document`, `audio`.

### Send Media File

```http
POST /api/send/:instanceId/media
Cookie: session={session_cookie}
Content-Type: multipart/form-data
```

Form fields: `to` (required), `file` (required), `caption` (optional).

### Check Phone Number

```http
POST /api/check/:instanceId
Cookie: session={session_cookie}
Content-Type: application/json
```

```json
{
  "phone": "905xxxxxxxxx"
}
```

---

## Group Messaging API

Group operations via instance ID or phone number (requires session cookie):

### By Instance ID

| Method | Endpoint                                | Description              |
|:-------|:----------------------------------------|:-------------------------|
| GET    | `/api/groups/:instanceId`               | List all groups          |
| POST   | `/api/send-group/:instanceId`           | Send text to group       |
| POST   | `/api/send-group/:instanceId/media`     | Send media file to group |
| POST   | `/api/send-group/:instanceId/media-url` | Send media URL to group  |

### By Phone Number

| Method | Endpoint                                           | Description              |
|:-------|:---------------------------------------------------|:-------------------------|
| GET    | `/api/groups/by-number/:phoneNumber`               | List all groups          |
| POST   | `/api/send-group/by-number/:phoneNumber`           | Send text to group       |
| POST   | `/api/send-group/by-number/:phoneNumber/media`     | Send media file to group |
| POST   | `/api/send-group/by-number/:phoneNumber/media-url` | Send media URL to group  |

---

## File Manager API

File browser for the uploads directory. Both endpoints require the `admin` role, because the listing exposes every tenant directory:

| Method | Endpoint     | Description         |
|:-------|:-------------|:--------------------|
| GET    | `/api/files` | List uploaded files |
| DELETE | `/api/files` | Delete a file       |

---

## System Identity API

Company branding configuration (requires session cookie):

| Method | Endpoint               | Description                             |
|:-------|:-----------------------|:----------------------------------------|
| GET    | `/api/system/identity` | Get system identity (name, logos)       |
| POST   | `/api/system/identity` | Update identity (admin only, multipart) |

---

## Warming System API

WhatsApp conversation simulation management (requires session cookie):

### Scripts

| Method | Endpoint                   | Description      |
|:-------|:---------------------------|:-----------------|
| POST   | `/api/warming/scripts`     | Create script    |
| GET    | `/api/warming/scripts`     | List all scripts |
| GET    | `/api/warming/scripts/:id` | Get script by ID |
| PUT    | `/api/warming/scripts/:id` | Update script    |
| DELETE | `/api/warming/scripts/:id` | Delete script    |

### Script Lines

| Method | Endpoint                                        | Description       |
|:-------|:------------------------------------------------|:------------------|
| POST   | `/api/warming/scripts/:scriptId/lines`          | Create line       |
| GET    | `/api/warming/scripts/:scriptId/lines`          | List all lines    |
| GET    | `/api/warming/scripts/:scriptId/lines/:id`      | Get line by ID    |
| PUT    | `/api/warming/scripts/:scriptId/lines/:id`      | Update line       |
| DELETE | `/api/warming/scripts/:scriptId/lines/:id`      | Delete line       |
| POST   | `/api/warming/scripts/:scriptId/lines/generate` | AI-generate lines |
| PUT    | `/api/warming/scripts/:scriptId/lines/reorder`  | Reorder lines     |

### Templates

| Method | Endpoint                     | Description        |
|:-------|:-----------------------------|:-------------------|
| POST   | `/api/warming/templates`     | Create template    |
| GET    | `/api/warming/templates`     | List all templates |
| GET    | `/api/warming/templates/:id` | Get template by ID |
| PUT    | `/api/warming/templates/:id` | Update template    |
| DELETE | `/api/warming/templates/:id` | Delete template    |

### Rooms (Execution)

| Method | Endpoint                         | Description            |
|:-------|:---------------------------------|:-----------------------|
| POST   | `/api/warming/rooms`             | Create room            |
| GET    | `/api/warming/rooms`             | List all rooms         |
| GET    | `/api/warming/rooms/:id`         | Get room by ID         |
| PUT    | `/api/warming/rooms/:id`         | Update room            |
| DELETE | `/api/warming/rooms/:id`         | Delete room            |
| PATCH  | `/api/warming/rooms/:id/status`  | Update room status     |
| POST   | `/api/warming/rooms/:id/restart` | Restart room execution |

### Logs

| Method | Endpoint                | Description   |
|:-------|:------------------------|:--------------|
| GET    | `/api/warming/logs`     | List all logs |
| GET    | `/api/warming/logs/:id` | Get log by ID |

---

## Worker Config API

Blast outbox worker configuration (requires session cookie):

| Method | Endpoint                                   | Description                    |
|:-------|:-------------------------------------------|:-------------------------------|
| POST   | `/api/blast-outbox/configs`                | Create worker config           |
| GET    | `/api/blast-outbox/configs`                | List all configs               |
| GET    | `/api/blast-outbox/configs/:id`            | Get config by ID               |
| PUT    | `/api/blast-outbox/configs/:id`            | Update config                  |
| DELETE | `/api/blast-outbox/configs/:id`            | Delete config                  |
| POST   | `/api/blast-outbox/configs/:id/toggle`     | Toggle config enabled/disabled |
| GET    | `/api/blast-outbox/available-circles`      | List available circles         |
| GET    | `/api/blast-outbox/available-applications` | List available applications    |

The API never returns `webhook_secret`. An update without the field keeps the stored secret, and an empty text removes it.

---

## Outbox REST API

External applications can enqueue WhatsApp messages via REST API using API keys instead of direct database access.

### Generate an API Key

Create an API key from the Profile page in the web UI, or via the API:

```http
POST /api/api-keys
Cookie: session={session_cookie}
Content-Type: application/json
```

```json
{
  "name": "My CRM Integration",
  "application": "marketing"
}
```

The raw key (`hwa_...`) is returned once and cannot be retrieved again. Store it securely.

The enqueue routes need the `admin` or `user` role. A key of a `viewer` gets 403 and can only read.

### Enqueue a Single Message

```http
POST /api/outbox/enqueue
X-API-Key: hwa_your_api_key_here
Content-Type: application/json
```

```json
{
  "destination": "905xxxxxxxxx",
  "message": "Hello from my app!",
  "application": "marketing",
  "table_id": "order_12345",
  "file": "https://example.com/receipt.pdf"
}
```

| Field         | Required | Description                                                         |
|:--------------|:---------|:--------------------------------------------------------------------|
| `destination` | yes      | Recipient phone number                                              |
| `message`     | yes      | Message body                                                        |
| `application` | yes      | Application name the worker config routes on                        |
| `table_id`    | no       | Free-form correlation id echoed back in the worker webhook callback |
| `file`        | no       | Media URL sent with the message; needs `allow_media` in the config  |
| `type`        | no       | Message type, stored as `1` when omitted or `0`                     |
| `priority`    | no       | Stored and returned, but does not affect dispatch order             |

Delivery order is strict FIFO by `insertDateTime`, so `priority` cannot move a message up the queue.

**Response:**

```json
{
  "success": true,
  "message": "Message enqueued",
  "data": { "id_outbox": 42 }
}
```

### Enqueue a Batch

```http
POST /api/outbox/enqueue-batch
X-API-Key: hwa_your_api_key_here
Content-Type: application/json
```

```json
{
  "messages": [
    { "destination": "905xxx", "message": "Message 1", "application": "marketing" },
    { "destination": "905yyy", "message": "Message 2", "application": "marketing" }
  ]
}
```

Maximum 1000 messages per batch.

**Response:**

```json
{
  "success": true,
  "message": "Batch enqueued",
  "data": { "ids": [42, 43], "count": 2 }
}
```

### Check Message Status

```http
GET /api/outbox/status/42
X-API-Key: hwa_your_api_key_here
```

Status codes: `0` = Pending, `1` = Sent, `2` = Failed, `3` = Processing

### List Messages

```http
GET /api/outbox/messages?application=marketing&status=0&page=1&limit=50
X-API-Key: hwa_your_api_key_here
```

---

## WebSocket Events

### Global WebSocket -- System Events (Session Required)

```
ws://{host}:{port}/ws
```

The browser sends the `session` cookie automatically on same-origin WebSocket upgrade — no ticket exchange or query token. The upgrade handshake rejects any `Origin` header that is not in `CORS_ALLOW_ORIGINS`; a request with no `Origin` header at all is accepted, so non-browser clients (curl, Postman) still work. Non-admin clients only receive events for instances they own (user-scoped filtering via the `user_instances` table).

Monitors QR code generation, login/logout events, connection status changes, and system-wide notifications.

### Instance-Specific WebSocket -- Incoming Messages (Session Required)

```
ws://{host}:{port}/api/listen/{instanceId}
```

Cookie-based auth (same as the global endpoint). Only streams the incoming messages and the system events of the specified instance, after the access check passes. Use `/ws` for the events of every instance.

**Event payload:**

```json
{
  "event": "incoming_message",
  "timestamp": "2025-12-07T23:22:00Z",
  "data": {
    "instance_id": "instance123",
    "from": "905123456789@s.whatsapp.net",
    "chat": "905123456789@s.whatsapp.net",
    "from_me": false,
    "message": "Hello World",
    "timestamp": 1733587980,
    "is_group": false,
    "message_id": "3EB0ABC123DEF456",
    "push_name": "John Doe"
  }
}
```

---

## Webhook Integration

### Configure Webhook per Instance

```http
POST /api/instances/:instanceId/webhook-setconfig
Cookie: session={session_cookie}
Content-Type: application/json
```

```json
{
  "url": "https://your-app.com/wa-webhook",
  "secret": "your-webhook-secret"
}
```

When a secret is configured, Charon signs every outgoing webhook using HMAC-SHA256 over a timestamped payload:

| Detail    | Value                                                  |
|:----------|:-------------------------------------------------------|
| Headers   | `X-Charon-Timestamp`, `X-Charon-Signature`             |
| Algorithm | HMAC-SHA256                                            |
| Message   | `timestamp` + `.` + raw HTTP request body              |
| Key       | Instance-specific `webhook_secret`                     |
| Timestamp | Unix seconds since epoch, sent as `X-Charon-Timestamp` |

**Receiver-side verification recipe:**

```python
import hmac, hashlib, time

ts = request.headers["X-Charon-Timestamp"]
sig = request.headers["X-Charon-Signature"]
body = request.get_data()  # raw bytes

# Reject timestamps outside a replay window (recommend 5 minutes)
if abs(time.time() - int(ts)) > 300:
    return 401

mac = hmac.new(secret.encode(), f"{ts}.".encode() + body, hashlib.sha256)
if not hmac.compare_digest(mac.hexdigest(), sig):
    return 401
```

**Webhook payload** follows the same format as the WebSocket `incoming_message` event shown above.

### Retry and Idempotency

Charon retries failed webhook deliveries up to 3 additional times (initial attempt + 3 retries = 4 total). Retries use exponential backoff with the delay sequence `1s → 5s → 30s`. A 4xx response is treated as receiver-owned and stops retries immediately; 5xx and transport errors trigger a retry. Receivers should:

- Treat webhooks as **at-least-once delivery** and make handlers idempotent
- Deduplicate on a stable field (e.g. `data.message_id` for incoming messages, `data.id_outbox` for outbox callbacks)
- Reject duplicate `X-Charon-Timestamp` values within the replay window

### Worker Outbox Callback

When the blast outbox worker processes a message, it sends a webhook callback to the `webhook_url` configured in the worker config:

```json
{
  "event": "outbox.processed",
  "timestamp": "2026-03-30T12:00:00Z",
  "data": {
    "id_outbox": 42,
    "status": 1,
    "status_text": "success",
    "destination": "905xxxxxxxxx",
    "from_number": "905111111111",
    "application": "marketing",
    "table_id": "order_12345",
    "error_msg": ""
  }
}
```

Signed with `X-Charon-Signature` (HMAC-SHA256) if `webhook_secret` is configured.

---

## Admin API

Admin-only endpoints (requires session cookie with `admin` role):

| Method | Endpoint                                     | Description                    |
|:-------|:---------------------------------------------|:-------------------------------|
| GET    | `/api/admin/stats`                           | System-wide statistics         |
| POST   | `/api/admin/users`                           | Create new user (admin only)   |
| GET    | `/api/admin/users`                           | List all users (paginated)     |
| GET    | `/api/admin/users/:id`                       | Get user details               |
| PATCH  | `/api/admin/users/:id`                       | Update user (role, active)     |
| DELETE | `/api/admin/users/:id`                       | Delete user                    |
| GET    | `/api/admin/users/:id/instances`             | List user's assigned instances |
| POST   | `/api/admin/users/:id/instances`             | Assign instance to user        |
| DELETE | `/api/admin/users/:id/instances/:instanceId` | Revoke instance from user      |

Admin self-deletion is blocked. The last remaining admin cannot be deleted.

## API Key Management

Manage API keys for external integrations (requires session cookie):

| Method | Endpoint            | Description                     |
|:-------|:--------------------|:--------------------------------|
| POST   | `/api/api-keys`     | Create a new API key            |
| GET    | `/api/api-keys`     | List all API keys for your user |
| DELETE | `/api/api-keys/:id` | Revoke and delete an API key    |

API keys use the `X-API-Key` header and are scoped per user. The raw key (`hwa_...32hex`) is shown only once on creation — it is stored as a SHA-256 hash. An optional `application` field locks the key to a specific outbox application. Creating and deleting a key needs the `admin` or `user` role; a `viewer` can only list.

---

## Contacts API

Contact management endpoints (requires session cookie + instance access):

| Method | Endpoint                                       | Description                       |
|:-------|:-----------------------------------------------|:----------------------------------|
| GET    | `/api/contacts/:instanceId`                    | List contacts (paginated, search) |
| GET    | `/api/contacts/:instanceId/export?format=xlsx` | Export contacts (xlsx or csv)     |
| GET    | `/api/contacts/:instanceId/:jid`               | Contact detail by JID             |
| GET    | `/api/contacts/:instanceId/:jid/mutual-groups` | Mutual groups with contact        |

---

## Pagination

The following list endpoints accept standard `?page=<n>&limit=<n>` query parameters:

| Endpoint                        | Default `limit` | Max `limit` | Out-of-range `limit` |
|:--------------------------------|:----------------|:------------|:---------------------|
| `GET /api/instances`            | 100             | 500         | clamped to 500       |
| `GET /api/admin/users`          | 20              | 100         | falls back to 20     |
| `GET /api/outbox/messages`      | 50              | 100         | falls back to 50     |
| `GET /api/contacts/:instanceId` | 50              | 50          | clamped to 50        |
| `GET /api/warming/logs`         | 100             | 500         | falls back to 100    |

`page` is 1-indexed. Responses carry the `total` count alongside the items array so the caller can render pagination controls.

`GET /api/instances` and `GET /api/contacts/:instanceId` clamp an oversized `limit` down to the maximum. The other endpoints silently reset it to their default, so requesting `limit=1000` returns the default page size rather than an error.

Warming list endpoints (`scripts`, `templates`, `rooms`) currently return the full user-scoped set without pagination — filter client-side if needed.

---

## API Reference

An OpenAPI 3.0 specification is included in `api_docs/openapi.json` — routes, cookie/API-key auth schemes, and request/response schemas for 69 paths (94 operations). A test compares its routes with the routes of the server; if a schema and the runtime diverge, treat the running code as canonical and file a report.

---

## Version Management

The `VERSION` file at the repository root is the single source of truth for the project version. A release updates four places, in this order:

1. `VERSION`
2. `CHANGELOG.md` top heading (`## [x.y.z] - YYYY-MM-DD`)
3. The version in `web/package.json` and `web/package-lock.json`
4. The git tag pushed after the commit (`git tag vX.Y.Z && git push --tags`)

Run `make build` before tagging. The Makefile injects the version through `-ldflags` (`main.version`, `main.commit`, `main.buildDate`), and only the full build surfaces link-time errors that a bare `go build` can miss.

`main.go` never hard-codes a version: `resolveVersion()` returns the ldflag value when present and otherwise reads the `VERSION` file at startup. A binary built outside the Makefile therefore reports whatever `VERSION` contains, so keep that file in step with the tag.

The release job fails when `CHANGELOG.md` has no section for the tag. Nothing checks the other places: a tag with a stale `VERSION` or `web/package.json` still produces release artifacts, so check them by hand.

## License

Charon is licensed under the [GNU General Public License v3.0](LICENSE). The binaries link `go.mau.fi/libsignal`, which is GPL-3.0. Release archives list the licenses of all linked components in `THIRD_PARTY_LICENSES.txt`.

## Disclaimer

This project is intended for educational and research purposes only. Use at your own risk.

---

[![Go Version](https://img.shields.io/github/go-mod/go-version/KilimcininKorOglu/charon-wa)](https://github.com/KilimcininKorOglu/charon-wa)
[![GitHub issues](https://img.shields.io/github/issues/KilimcininKorOglu/charon-wa)](https://github.com/KilimcininKorOglu/charon-wa/issues)
[![GitHub stars](https://img.shields.io/github/stars/KilimcininKorOglu/charon-wa)](https://github.com/KilimcininKorOglu/charon-wa)
