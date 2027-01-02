# Charon

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/brand/logo-dark.svg">
  <img src="docs/brand/logo-light.svg" alt="Charon logo: a hooded ferryman in a boat, inside a speech bubble" width="320">
</picture>

[![Go Version](https://img.shields.io/github/go-mod/go-version/KilimcininKorOglu/charon-wa)](go.mod)
[![GitHub issues](https://img.shields.io/github/issues/KilimcininKorOglu/charon-wa)](https://github.com/KilimcininKorOglu/charon-wa/issues)
[![GitHub stars](https://img.shields.io/github/stars/KilimcininKorOglu/charon-wa)](https://github.com/KilimcininKorOglu/charon-wa)

Charon is a self-hosted REST API and web UI that runs many WhatsApp accounts from one server. It is written in Go and uses [whatsmeow](https://github.com/tulir/whatsmeow) and PostgreSQL.

Charon sends and receives messages in real time, warms up new numbers, and sends queued messages with a separate outbox worker. The web UI is a React app with a dark and a light theme that also works on phones.

## Table of Contents

- [Key Features](#key-features)
- [Tech Stack](#tech-stack)
- [Getting Started](#getting-started)
- [Send Your First Message](#send-your-first-message)
- [Configuration](#configuration)
- [Phone Numbers](#phone-numbers)
- [Deployment](#deployment)
- [Local Development](#local-development)
- [Web UI](#web-ui)
- [Authentication](#authentication)
- [AI Applications (MCP)](#ai-applications-mcp)
- [API Overview](#api-overview)
- [Profile and API Keys](#profile-and-api-keys)
- [Instances](#instances)
- [Messages](#messages)
- [Groups](#groups)
- [Contacts](#contacts)
- [Outbox Queue](#outbox-queue)
- [Outbox Worker Configuration](#outbox-worker-configuration)
- [Warming](#warming)
- [WebSocket Events](#websocket-events)
- [Webhooks](#webhooks)
- [Administration](#administration)
- [Health Check](#health-check)
- [HTTP Caching and Search Engines](#http-caching-and-search-engines)
- [Releases](#releases)
- [License](#license)
- [Disclaimer](#disclaimer)

## Key Features

**WhatsApp accounts (instances)**

- Run many WhatsApp accounts at the same time and link each one with a QR code.
- Sessions are stored in PostgreSQL. After a restart the accounts reconnect one after another, with a random delay between them.
- Group accounts in circles, and exclude an account from the queue with its `used` flag.
- Link a logged-out account again without creating a new instance.
- Each account gets a random device name (operating system and a short ID).

**Messages**

- Send text, images, videos, audio and documents to persons and groups, from an upload or a URL.
- Select the sender by instance ID or by phone number.
- Check that a number is on WhatsApp before the message is sent.
- Show "typing" to the recipient, with a random delay before each message.
- Receive incoming messages through a WebSocket or a signed webhook.

**Outbox queue**

- Put messages in a queue through the REST API. A separate worker sends them in the order of arrival.
- Each worker configuration has its own applications, circle, sending interval and callback URL.
- Messages wait in the queue while the API or the WhatsApp accounts are offline.

**Warming**

- Let two of your accounts talk to each other with a script.
- Answer a person automatically with a script or with Google Gemini.
- Test a room in simulation mode, which sends nothing.

**Access control**

- Three roles (`admin`, `user`, `viewer`) and access per instance.
- Server-side sessions for the web UI, and API keys for other applications.
- Single sign-on (SSO) with an OpenID Connect provider such as Google, Microsoft Entra ID, Keycloak, Authentik or Okta.
- Two MCP servers, one for users and one for admins, so AI applications such as Claude can use Charon.
- An audit log of logins and of changes to users, access and API keys.

## Tech Stack

| Component | Technology                                                                                                  |
|:----------|:------------------------------------------------------------------------------------------------------------|
| Backend   | Go 1.27.5, [Echo v4](https://echo.labstack.com/), [Gorilla WebSocket](https://github.com/gorilla/websocket) |
| WhatsApp  | [whatsmeow](https://github.com/tulir/whatsmeow)                                                             |
| Database  | PostgreSQL 13 or later                                                                                      |
| AI        | Google Gemini API (optional)                                                                                |
| Web UI    | React 19, TypeScript, Vite 8, Tailwind CSS v4, Zustand v5                                                   |
| Container | Docker and Docker Compose                                                                                   |

Charon has two binaries: `charon` (the API server, which also serves the web UI) and `worker` (the outbox worker, needed only for the queue).

## Getting Started

### Requirements

- Go 1.27.5 or later, and a C compiler, because the API server uses CGO
- Node.js 24 or later with npm
- PostgreSQL 13 or later
- Make

### Install

1. Create two databases, one for the WhatsApp sessions and one for the application:

   ```sql
   CREATE DATABASE whatsmeow;
   CREATE DATABASE charon;
   ```

2. Copy the example settings with `cp .env.example .env`. To run Charon on your own computer, change these values in `.env`:

   ```bash
   # Your PostgreSQL password. A local PostgreSQL usually has no TLS.
   DATABASE_URL=postgres://postgres:YOUR_PASSWORD@localhost:5432/whatsmeow?sslmode=disable
   APP_DATABASE_URL=postgres://postgres:YOUR_PASSWORD@localhost:5432/charon?sslmode=disable
   OUTBOX_DATABASE_URL=

   # The address has no HTTPS.
   COOKIE_SECURE=false

   # Show incoming messages on the Messages page.
   CHARON_ENABLE_WEBSOCKET_INCOMING_MSG=true
   ```

   `PHONE_DEFAULT_REGION` is `TR` in the example. Set it to your country.

3. Build the web UI and the binaries, then start the server:

   ```bash
   cd web && npm ci && npm run build && cd ..
   make build
   ./bin/charon
   ```

4. Open `http://localhost:2121` and sign in with `admin` / `admin123`. Charon creates this account at startup when there is no active admin. Change the password immediately.

The server creates its tables at startup. Start it from the repository root, because it reads `web/dist` and writes `uploads` relative to the working directory.

### Start the outbox worker

1. Create an API key with an `admin` account on the Profile page.
2. Set it as `WORKER_API_KEY` in `.env`.
3. Run `./bin/worker` in a second terminal.

## Send Your First Message

1. Open the Instances page, create an instance and scan the QR code with WhatsApp on your phone.
2. Create an API key on the Profile page.
3. Send a message with the ID of the instance:

   ```bash
   curl -X POST http://localhost:2121/api/send/INSTANCE_ID \
     -H "X-API-Key: hwa_your_api_key" \
     -H "Content-Type: application/json" \
     -d '{"to": "+919000000000", "message": "Hello from Charon!"}'
   ```

   ```json
   {
     "success": true,
     "message": "Message sent successfully",
     "data": {
       "messageId": "3EB0ABC123DEF456",
       "timestamp": 1798804800,
       "to": "+919000000000",
       "verified": true
     }
   }
   ```

## Configuration

Charon reads its settings from environment variables and from a `.env` file in the working directory. An environment variable wins over the file. [`.env.example`](.env.example) contains all settings.

### Required

| Variable             | Used by     | Description                                                                                                                                                                      |
|:---------------------|:------------|:---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `DATABASE_URL`       | API         | PostgreSQL URL of the WhatsApp sessions                                                                                                                                          |
| `APP_DATABASE_URL`   | API, worker | PostgreSQL URL of the application data                                                                                                                                           |
| `BASEURL`            | API         | Address of the web UI without a protocol, for example `charon.example.com` or `localhost:2121`. SSO, MCP and link previews use it                                                |
| `CORS_ALLOW_ORIGINS` | API         | Comma-separated origins that may use the API and the WebSockets, each with `http://` or `https://`. Include the address of the web UI itself. The server does not start with `*` |
| `WORKER_API_KEY`     | Worker      | API key of an `admin` account                                                                                                                                                    |

Use `sslmode=require` in the database URLs in production.

### Server and sessions

| Variable         | Default | Description                                                                                                                   |
|:-----------------|:--------|:------------------------------------------------------------------------------------------------------------------------------|
| `PORT`           | `2121`  | Port of the API server                                                                                                        |
| `BEHIND_PROXY`   | `false` | Set to `true` behind a reverse proxy, so that Charon reads the client address from `X-Real-IP`                                |
| `SESSION_EXPIRY` | `168h`  | A session ends after this time without activity, in hours or minutes such as `24h` or `90m`. Every session ends after 30 days |
| `COOKIE_SECURE`  | `true`  | Set to `false` only for plain HTTP during development                                                                         |

### Messages

| Variable                               | Default | Description                                                                                      |
|:---------------------------------------|:--------|:-------------------------------------------------------------------------------------------------|
| `CHARON_ENABLE_WEBSOCKET_INCOMING_MSG` | `false` | Send incoming messages to the WebSocket clients. The Messages page of the web UI needs it        |
| `CHARON_ENABLE_WEBHOOK`                | `false` | Send incoming messages to the webhook of each instance                                           |
| `CHARON_TYPING_DELAY_MIN`              | --      | Shortest typing delay in seconds                                                                 |
| `CHARON_TYPING_DELAY_MAX`              | --      | Longest typing delay in seconds                                                                  |
| `SKIP_WHATSAPP_REGISTRATION_CHECK`     | `false` | Do not check that a number is on WhatsApp before sending                                         |
| `PHONE_DEFAULT_REGION`                 | --      | Country of numbers without a country code, for example `TR`. See [Phone Numbers](#phone-numbers) |

Without the two typing delays, the delay depends on the length of the message and lasts 3 to 30 seconds. The outbox worker waits up to 5 minutes for the API to send a message. `.env.example` sets the delays to 1 and 3.

The old names `PHONE_COUNTRY_CODE` and `ALLOW_9_DIGIT_PHONE_NUMBER` still work but are deprecated.

### Limits

| Variable                    | Default | Description                                                    |
|:----------------------------|:--------|:---------------------------------------------------------------|
| `MAX_INSTANCES_PER_USER`    | `10`    | Instances that a user who is not an admin can create           |
| `OUTBOX_MAX_DAILY_PER_USER` | `10000` | Messages that a user can queue per day                         |
| `RATE_LIMIT_PER_SECOND`     | `10`    | Requests per second from one IP address, `/assets` not counted |
| `RATE_LIMIT_BURST`          | `20`    | Requests that may arrive at once                               |
| `RATE_LIMIT_WINDOW_MINUTES` | `3`     | Minutes until an inactive address is forgotten                 |
| `MAX_FILE_SIZE_IMAGE_MB`    | `5`     | Largest image that can be sent                                 |
| `MAX_FILE_SIZE_VIDEO_MB`    | `16`    | Largest video that can be sent                                 |
| `MAX_FILE_SIZE_AUDIO_MB`    | `16`    | Largest audio file that can be sent                            |
| `MAX_FILE_SIZE_DOCUMENT_MB` | `100`   | Largest document that can be sent                              |
| `MAX_AVATAR_SIZE_MB`        | `1`     | Largest avatar or logo upload                                  |
| `ALLOWED_AVATAR_TYPES`      | all     | Allowed avatar and logo types: `jpg,jpeg,png,webp,ico`         |

**Size of a request.** A request body can have at most 1 MB and a batch of outbox messages 10 MB. A file upload can have 1 MB more than the largest of the four `MAX_FILE_SIZE_*_MB` values, so 101 MB by default. The server answers a larger one with `413`. A reverse proxy in front of Charon can have its own limit.

**Number of requests.** `POST /login`, `POST /logout`, `GET /auth/sso/login` and `GET /auth/sso/callback` each have a limit of 5 requests per minute for each address. All rate limits count the addresses of one IPv6 `/64` network as one address. Above a limit the answer is `429`, and `Retry-After` has the waiting time in seconds. The outbox worker has no such limit. It sends at most 10 messages per second for each user, so one user cannot delay the others.

**Uploads.** `UPLOAD_DIR` (default `./uploads`) is the directory of the avatars and logos. When you change it, move the existing files to the new directory once.

### Outbox

| Variable              | Used by     | Default                            | Description                                 |
|:----------------------|:------------|:-----------------------------------|:--------------------------------------------|
| `OUTBOX_DATABASE_URL` | API, worker | value of `APP_DATABASE_URL`        | Separate PostgreSQL database for the queue  |
| `OUTBOX_API_BASEURL`  | Worker      | `http://localhost:` and the `PORT` | Address at which the worker reaches the API |

Charon creates its tables only in the application database. Create the `outbox` table yourself in a separate outbox database. If you created it for version 1.4.0 or earlier, run `ALTER TABLE outbox ALTER COLUMN file TYPE TEXT;` there. Without it, a file URL of more than 255 characters is refused with `500`.

### Warming and AI

| Variable                          | Default               | Description                                              |
|:----------------------------------|:----------------------|:---------------------------------------------------------|
| `WARMING_WORKER_ENABLED`          | `false`               | Run rooms in which two accounts talk to each other       |
| `WARMING_WORKER_INTERVAL_SECONDS` | `5`                   | Seconds between two checks for rooms that are due        |
| `WARMING_AUTO_REPLY_ENABLED`      | `false`               | Answer persons in auto-reply rooms                       |
| `WARMING_AUTO_REPLY_COOLDOWN`     | `60`                  | Shortest time in seconds between two answers of a room   |
| `AI_ENABLED`                      | `false`               | Allow answers from AI. Each room also has its own switch |
| `GEMINI_API_KEY`                  | --                    | API key for Google Gemini                                |
| `GEMINI_DEFAULT_MODEL`            | `gemini-flash-latest` | Model of rooms without their own model                   |
| `AI_DEFAULT_PROVIDER`             | `gemini`              | AI provider. Gemini is the only supported one            |
| `AI_CONVERSATION_HISTORY_LIMIT`   | `10`                  | Earlier messages that the model receives                 |
| `AI_DEFAULT_TEMPERATURE`          | `0.7`                 | Randomness of the answers, from 0 to 2                   |
| `AI_DEFAULT_MAX_TOKENS`           | `150`                 | Longest answer in tokens, without the model's thinking   |

## Phone Numbers

Charon checks every number with Google libphonenumber against the numbering plan of its country. It stores numbers as digits with the country code and without `+`, for example `905551234567`.

`PHONE_DEFAULT_REGION` is an ISO 3166-1 alpha-2 code. It decides how a number without a country code is read. With `TR`:

| Input                | Result         | Reason                                                               |
|:---------------------|:---------------|:---------------------------------------------------------------------|
| `0555 123 45 67`     | `905551234567` | National number of the default region                                |
| `5551234567`         | `905551234567` | National number without the leading zero                             |
| `+1 202 555 0134`    | `12025550134`  | `+` marks an international number in every region                    |
| `0090 555 123 45 67` | `905551234567` | `00` is the international prefix                                     |
| `628123456789`       | `628123456789` | Not valid in the region, and long enough to be read as international |
| `2025550134`         | rejected       | Not valid in the region, and too short to be read as international   |

When the region is empty, every number needs a country code and a leading `+`.

Send a number with its country code and `+` whenever you can. The digits of a foreign number can also be a valid national number: with `TR`, `5351234567` is a Turkish number, and only `+5351234567` reaches Cuba. This also holds for a number that Charon returned, because its answers have no `+`.

**Change the region.** An admin can change the region on the System page or with `POST /api/system/phone-config`. The stored value wins over `PHONE_DEFAULT_REGION`. The API uses it at once and the worker within 30 seconds. Set `PHONE_DEFAULT_REGION` on the worker too, because it reads the numbers of queued messages itself.

**Country of a user.** Each user can choose a country on the Profile page. It only preselects the country in the phone fields of the web UI. The server always uses the system region.

**Upgrade from a version before 1.4.0.** At its first start the API converts the stored numbers of instances, warming rooms and pending outbox messages once. It keeps the old values in the table `phone_backfill_backup_v1`. [docs/DR.md](docs/DR.md) contains the statements to restore them.

## Deployment

### Docker

The image contains both binaries and the web UI. It starts the API server by default.

```bash
docker build -t charon:latest .

docker network create charon

docker run -d --name charon-api --network charon --env-file .env \
  --restart unless-stopped --stop-timeout 40 \
  -p 2121:2121 -v charon-uploads:/app/uploads charon:latest

docker run -d --name charon-worker --network charon --env-file .env \
  --restart unless-stopped --stop-timeout 330 \
  -e OUTBOX_API_BASEURL=http://charon-api:2121 charon:latest ./worker
```

- Inside a container `localhost` is the container itself. The database URLs must therefore name a host that the container can reach.
- The stop timeouts let running requests and the current message end. After a shorter one a message can be sent twice.

### Release archives

Each [release](https://github.com/KilimcininKorOglu/charon-wa/releases) has archives for Linux (amd64 and arm64) with both binaries, the web UI and the example settings. You need only a PostgreSQL server:

```bash
mkdir charon && tar -xzf charon-wa_linux_amd64.tar.gz -C charon && cd charon
cp .env.example .env   # then enter your values
./charon
```

Start `./worker` in the same directory when you use the queue.

### HTTPS and reverse proxy

Charon serves plain HTTP. Put a reverse proxy with a TLS certificate in front of it and set these values for `https://charon.example.com`:

```bash
BASEURL=charon.example.com
CORS_ALLOW_ORIGINS=https://charon.example.com
COOKIE_SECURE=true
BEHIND_PROXY=true
```

The proxy must set `X-Real-IP` to the address of the client and replace a value that the client sent. It must also pass on WebSocket connections (`/ws` and `/api/listen/`). Allow no direct access to the port of Charon, because a client could then choose its own address.

### Docker Compose on Coolify

`docker-compose.yml` is written only for [Coolify](https://coolify.io) and joins its external `coolify` network. Without Coolify use one of the ways above. PostgreSQL runs as a separate resource, and the proxy of Coolify provides the domain and TLS. The worker reaches the API on a private network of the stack as `charon-internal-api`, because other applications on the `coolify` network can have a service `api` too.

| Service   | Description                                                                                   |
|:----------|:----------------------------------------------------------------------------------------------|
| `db-init` | Creates the databases `whatsmeow` and `charon` once. It needs `DB_INIT_URL`, a PostgreSQL URL |
| `api`     | API server on port 2121, with the uploads in the volume `charon-uploads`                      |
| `worker`  | Outbox worker from the same image                                                             |

Set the variables of the [section above](#https-and-reverse-proxy) and of the [configuration](#configuration) in Coolify.

### Updates and backups

Back up both databases and read [CHANGELOG.md](CHANGELOG.md) before you update. The API adds missing tables and columns at every start, so an update needs no manual migration. [docs/DR.md](docs/DR.md) describes backup and recovery.

**Upgrade from 1.4.0 to 1.5.0:**

- The first start deletes the table `worker_system_logs` with its rows. The log of the worker has the same information.
- An outbox worker of an admin now sends only from accounts that are assigned to the admin. Assign the accounts on the Users page before the update, or the messages wait in the queue.
- Set `RATE_LIMIT_BURST` to at least 20 if you set it yourself.
- Move `uploads/system` into the new directory if you changed `UPLOAD_DIR`.
- A monitor that sends `Accept: text/html` must use `/health` and not `/`.

## Local Development

### Commands

| Command                  | Description                                              |
|:-------------------------|:---------------------------------------------------------|
| `make build`             | Build both binaries for this computer                    |
| `make run`               | Build and start the API server                           |
| `make test`              | Run all Go tests                                         |
| `make lint`              | Check the format of the Go code and run `go vet`         |
| `make fmt`               | Format the Go code                                       |
| `make build-linux`       | Build for Linux (amd64 and arm64)                        |
| `make build-windows`     | Build for Windows (amd64)                                |
| `make build-darwin`      | Build for macOS (amd64 and arm64)                        |
| `make build-all`         | Build for all three systems                              |
| `make build-web`         | Install the locked npm packages and build the web UI     |
| `make goreleaser`        | Build the release archives in Docker and publish nothing |
| `make clean`             | Delete the built binaries                                |
| `cd web && npm run dev`  | Start the web UI with hot reload                         |
| `cd web && npm run lint` | Run ESLint                                               |

The builds for Linux and Windows need zig (`brew install zig`). `make build-darwin` needs a Mac with the Xcode command line tools. `make build-windows`, and therefore `make build-all`, needs zig 0.16 or later, because older versions do not know a linker flag of Go. The release archives are built without zig. On Windows `build.bat` has the same commands without `make`, for example `build.bat build`. It cannot build for macOS.

The tests that need PostgreSQL are skipped without `TEST_DATABASE_URL`. Set it in the shell. Its user needs the right to create schemas:

```bash
TEST_DATABASE_URL="postgres://postgres:YOUR_PASSWORD@localhost:5432/charon?sslmode=disable" make test
```

### Docker stack

The computer compiles the Linux binaries and the containers only run them. The stack needs zig and a file `.env.docker`:

```bash
DATABASE_URL=postgres://charon:charon@postgres:5432/whatsmeow?sslmode=disable
APP_DATABASE_URL=postgres://charon:charon@postgres:5432/charon?sslmode=disable
# Create the key with an admin account after the first start, then run "make dev".
WORKER_API_KEY=
```

Until the key is set the worker stops and starts again. The other services work without it.

```bash
# Compile the Linux binaries
make dev-build

# Start PostgreSQL, the API, the worker and the web UI
docker compose -f docker-compose.local.yml up -d

# After a change in the Go code: compile and recreate the API and the worker
make dev

# Stop the stack
docker compose -f docker-compose.local.yml down
```

| Service    | Address on the host     | Description                                                               |
|:-----------|:------------------------|:--------------------------------------------------------------------------|
| `web`      | `http://localhost:8321` | Web UI with hot reload                                                    |
| `api`      | `http://localhost:8320` | API server                                                                |
| `postgres` | `localhost:8322`        | PostgreSQL 16, user and password `charon`. Only this computer can connect |
| `worker`   | --                      | Outbox worker                                                             |

The binaries are built for arm64. The data of the containers is in `docker-data/`. The API reconnects every WhatsApp account in its database when it starts.

## Web UI

| Page      | Description                                                               |
|:----------|:--------------------------------------------------------------------------|
| Dashboard | Statistics for admins and a live list of events                           |
| Instances | Create, link, edit and delete WhatsApp accounts, and set their webhook    |
| Messages  | Chat with contacts and groups, by instance or by phone number, with media |
| Contacts  | Search contacts, see their details and export them as XLSX or CSV         |
| Files     | Browse uploaded files and delete them (admin)                             |
| Warming   | Manage rooms, scripts and templates, and read the logs                    |
| Blast     | Manage the configurations of the outbox worker                            |
| Outbox    | See the queued messages and their status                                  |
| Users     | Manage users, roles and access to instances (admin)                       |
| Profile   | Change your name, avatar, password and country, and manage your API keys  |
| System    | Company details, logos, the default phone region, SSO and the MCP servers |

The API server serves the built web UI from `web/dist`.

## Authentication

The `/api` routes accept a session cookie or an API key, with two exceptions: the two enqueue routes of the outbox accept only an API key, and the creation and deletion of API keys and a change of the SSO or MCP settings need a session. The WebSocket `/ws` accepts only the cookie.

### Sessions

`POST /login` checks the username and the password and sets the cookie `session` (`HttpOnly`, `SameSite=Strict` and, by default, `Secure`).

```bash
curl -c cookies.txt -X POST http://localhost:2121/login \
  -H "Content-Type: application/json" \
  -d '{"username": "admin", "password": "your-password"}'

curl -b cookies.txt http://localhost:2121/api/me
```

- Each request extends the session, up to 30 days after the login. Charon writes this to the database at most once every 5 minutes per session.
- `POST /logout` ends the session. It needs no body. After a login with SSO the answer can hold `sso_logout_url`, the address that ends the session at the provider.
- Five wrong passwords from one address lock the account for that address for 15 minutes. The owner can still sign in from another address. 50 wrong passwords from all addresses in this time lock it for everybody. An IPv6 `/64` network counts as one address. The answer of a login is the same as for a wrong password. A wrong current password in a password change counts too.
- A change of the password or the role, a deactivation and a deletion end all sessions of the user and close the open WebSockets.

### Single sign-on (SSO)

An admin sets up SSO on the System page and can switch it on and off there. A change holds from the next login on, without a restart.

1. Register Charon as a web application at your OpenID Connect provider. Use the redirect address that the System page shows, for example `https://charon.example.com/auth/sso/callback`. It comes from `BASEURL`.
2. Enter the issuer address, the client ID and the client secret on the System page. The issuer needs HTTPS and a public address, and must match the provider exactly, also in the last slash. Examples are `https://accounts.google.com` and `https://login.microsoftonline.com/TENANT_ID/v2.0`.
3. For the sign-out, also register the two other addresses of the System page at the provider: the redirect address after sign-out (`/login`) and the back-channel logout address (`/auth/sso/backchannel-logout`).
4. Switch SSO on and save. Charon refuses to switch it on when the provider does not answer.

- **First login:** Charon connects the account that has the email address of the person. Later the user ID at the provider counts, so a changed address is no problem. A connected account keeps its role and its password.
- **Verified addresses:** The provider must mark the email address as verified. Microsoft Entra ID does not do this, so switch on "Trust unverified email addresses" for it. Use this only with a provider that your organization manages, because anyone who can set another person's address there can open that person's account.
- **New accounts:** Without an account a person is refused. An admin can let Charon create accounts for chosen email domains, with the role `user` or `viewer`. Such an account has no password.
- **Roles:** They come only from the Users page. Groups of the provider have no effect.
- **Password login:** An admin can switch it off for everyone except admins. It works again for everyone while SSO is off. `GET /auth/sso` tells without a login which ways to sign in are on.
- **Sign-out in Charon:** It ends the session in Charon and then opens the sign-out page of the provider, when the provider has one. Without this step the next person at the same computer could sign in without a password. Some providers then also end the sessions of the person in other browsers.
- **Sign-out at the provider:** The provider reports it to the back-channel address, and Charon ends the sessions of that login at once. Sessions that a password opened stay. The provider must support OpenID Connect Back-Channel Logout and must reach Charon over HTTPS.
- **Existing sessions:** They go on when SSO is switched off or an account is removed at the provider. Deactivate the user on the Users page to end them.

### API keys

Send the key in the header `X-API-Key`. A key has the role and the instance access of its owner on the other `/api` routes, so treat it like a password. Charon stores only its SHA-256 hash and shows the key once, when you create it. An invalid key gets `401`. A `503` means that the key could not be checked, so send the request again later.

An optional `application` binds the key to one application name of the outbox. It does not limit the other routes.

### Roles

| Role     | Access                                                                                                                                        |
|:---------|:----------------------------------------------------------------------------------------------------------------------------------------------|
| `admin`  | Everything                                                                                                                                    |
| `user`   | The instances that an admin assigned or that the user created, and the user's own warming data, worker configurations and outbox messages     |
| `viewer` | Read access to the instance list, warming, worker configurations and the outbox. No access to the routes of an instance, also not for reading |

An admin creates the accounts, or SSO creates them for the email domains that an admin allows. There is no public registration.

## AI Applications (MCP)

Charon has two servers for the Model Context Protocol (MCP). An AI application that supports MCP over HTTP can use them as tools.

| Server | Address      | Who can use it   | Tools                                                                                                            |
|:-------|:-------------|:-----------------|:-----------------------------------------------------------------------------------------------------------------|
| User   | `/mcp/user`  | Every API key    | WhatsApp accounts, messages, contacts, groups, webhooks, the outbox, worker configurations, warming, own profile |
| Admin  | `/mcp/admin` | Keys of an admin | Statistics, users, access to instances, uploaded files, company details, the default phone region                |

Both servers are off at first. An admin switches each one on or off on the System page. A change holds from the next request on.

1. Switch the server on and copy its address. It comes from `BASEURL`.
2. Create an API key on the Profile page.
3. Add the server to the AI application with the key in the header `Authorization: Bearer YOUR_API_KEY` or `X-API-Key: YOUR_API_KEY`.

For Claude Code:

```bash
claude mcp add --transport http charon https://charon.example.com/mcp/user \
  --header "Authorization: Bearer YOUR_API_KEY"
```

- **Rights:** A tool can do what the API key can do on the `/api` routes, and nothing more. The tools can send messages and change or delete data. Tools that delete are marked as destructive, but only the AI application decides whether it asks you first.
- **Login:** There is no login with OAuth. An application that supports only OAuth cannot connect.
- **Only in the web UI:** API keys, the SSO settings, the two switches, avatars and logos.
- **Files:** A tool sends a file from a public address. It cannot upload one.
- **Rate limit:** Each tool call counts as two requests of `RATE_LIMIT_PER_SECOND`.

## API Overview

[`api_docs/openapi.json`](api_docs/openapi.json) is an OpenAPI 3.0 description of all 75 paths. A test checks that its routes match the server.

Successful answers have the result in `data`:

```json
{ "success": true, "message": "Instances retrieved", "data": { "total": 0, "instances": [] } }
```

Errors have a text for people in `message` and a code for programs in `error.code`:

```json
{ "success": false, "message": "Session not found", "error": { "code": "SESSION_NOT_FOUND" } }
```

### Pagination

These lists accept `page` (from 1) and `limit`, and return the number of all matches in `total`:

| Endpoint                        | Default `limit` | Largest `limit` | Above the largest    |
|:--------------------------------|:----------------|:----------------|:---------------------|
| `GET /api/instances`            | 100             | 500             | uses 500             |
| `GET /api/contacts/:instanceId` | 50              | 50              | uses 50              |
| `GET /api/outbox/messages`      | 50              | 100             | uses the default 50  |
| `GET /api/admin/users`          | 20              | 100             | uses the default 20  |
| `GET /api/warming/logs`         | 100             | 500             | uses the default 100 |

The lists of warming rooms, scripts and templates have 500 entries on a page, unless `limit` asks for fewer.

## Profile and API Keys

| Method | Endpoint            | Description                                                                                    |
|:-------|:--------------------|:-----------------------------------------------------------------------------------------------|
| GET    | `/api/me`           | Get your profile                                                                               |
| PUT    | `/api/me`           | Change `full_name`, `avatar_url` or `phone_default_region`. An empty region follows the system |
| PUT    | `/api/me/password`  | Change the password with `old_password` and `new_password`                                     |
| POST   | `/api/me/avatar`    | Upload an avatar in the form field `avatar`. Charon stores it as WebP                          |
| GET    | `/api/api-keys`     | List your API keys                                                                             |
| POST   | `/api/api-keys`     | Create a key with `name` and an optional `application`. `data.key` holds the key               |
| DELETE | `/api/api-keys/:id` | Delete a key. It stops working at once                                                         |

A new password needs at least 6 characters and at most 72 bytes. Creating or deleting a key needs a session. A request with an API key gets `403`, so a leaked key cannot create another one. A `viewer` cannot create keys, but can delete the own ones from an earlier role.

## Instances

An instance is one WhatsApp account.

| Method | Endpoint                                       | Description                                                                                                                                    |
|:-------|:-----------------------------------------------|:-----------------------------------------------------------------------------------------------------------------------------------------------|
| POST   | `/api/login`                                   | Create an instance. This is not the login of a user                                                                                            |
| GET    | `/api/instances`                               | List the connected instances that you can use. `?all=true` also lists the others                                                               |
| PATCH  | `/api/instances/:instanceId`                   | Change `used`, `description` or `circle`                                                                                                       |
| DELETE | `/api/instances/:instanceId`                   | Delete the instance                                                                                                                            |
| GET    | `/api/qr/:instanceId`                          | Start the QR code login                                                                                                                        |
| DELETE | `/api/qr-cancel/:instanceId`                   | Cancel the QR code login                                                                                                                       |
| GET    | `/api/status/:instanceId`                      | Get the connection status                                                                                                                      |
| GET    | `/api/info-device/:instanceId`                 | Get the details of the linked account                                                                                                          |
| POST   | `/api/logout/:instanceId`                      | Log out from WhatsApp and keep the instance. `confirmed` is `false` when WhatsApp did not answer, so remove the linked device on the phone too |
| POST   | `/api/instances/:instanceId/webhook-setconfig` | Set the [webhook](#webhooks) for incoming messages                                                                                             |

### Link an account

1. Open the WebSocket `/ws`.
2. Create the instance with `POST /api/login` and a circle, for example `{"circle": "sales"}`. The answer contains `data.instanceId`.
3. Call `GET /api/qr/:instanceId`. The answer only confirms the start.
4. Draw the `qr_data` of each `QR_GENERATED` event as a QR code and scan it. A code is valid for about 60 seconds, then the next event brings a new one. The attempt ends after 3 minutes.
5. `QR_SUCCESS` confirms the link.

The Instances page of the web UI does all of this for you.

## Messages

| Method | Endpoint                                 | Description                                        |
|:-------|:-----------------------------------------|:---------------------------------------------------|
| POST   | `/api/send/:instanceId`                  | Send a text                                        |
| POST   | `/api/send/:instanceId/media`            | Send an uploaded file                              |
| POST   | `/api/send/:instanceId/media-url`        | Send a file from a URL                             |
| POST   | `/api/check/:instanceId`                 | Check whether the number in `phone` is on WhatsApp |
| POST   | `/api/by-number/:phoneNumber`            | Send a text                                        |
| POST   | `/api/by-number/:phoneNumber/media-file` | Send an uploaded file                              |
| POST   | `/api/by-number/:phoneNumber/media-url`  | Send a file from a URL                             |

In the `by-number` routes `:phoneNumber` is the number of the sender. Charon uses your online instance with this number, also when another user linked the same phone.

**Text**

```json
{ "to": "+919000000000", "message": "Hello from Charon!" }
```

**File from a URL.** `caption` and `mediaType` are optional. WhatsApp has no caption on audio, so the text of an audio file follows as a second message. `mediaType` is `image`, `video`, `audio` or `document`, and Charon detects it from the file name when it is missing. The URL must be public. When Charon gets no file from it, the answer is 400 with the code `DOWNLOAD_FAILED`, and `message` has the reason.

```json
{
  "to": "+919000000000",
  "mediaUrl": "https://example.com/image.jpg",
  "caption": "Our new catalog",
  "mediaType": "image"
}
```

The server keeps at most 100 MB of such files for one user at the same time, and 200 MB for all. A request above this gets 503 with the code `MEDIA_BUSY`. Send it again later.

**Uploaded file.** Send `multipart/form-data` with the fields `to`, `file` and optionally `caption`.

The answer comes after the typing delay. A client therefore needs a timeout that is longer than the largest delay.

## Groups

| Method | Endpoint                                           | Description            |
|:-------|:---------------------------------------------------|:-----------------------|
| GET    | `/api/groups/:instanceId`                          | List the groups        |
| POST   | `/api/send-group/:instanceId`                      | Send a text            |
| POST   | `/api/send-group/:instanceId/media`                | Send an uploaded file  |
| POST   | `/api/send-group/:instanceId/media-url`            | Send a file from a URL |
| GET    | `/api/groups/by-number/:phoneNumber`               | List the groups        |
| POST   | `/api/send-group/by-number/:phoneNumber`           | Send a text            |
| POST   | `/api/send-group/by-number/:phoneNumber/media`     | Send an uploaded file  |
| POST   | `/api/send-group/by-number/:phoneNumber/media-url` | Send a file from a URL |

The bodies are the same as for [messages](#messages), with `groupJid` in place of `to`:

```json
{ "groupJid": "120363000000000000@g.us", "message": "Hello, everyone!" }
```

## Contacts

| Method | Endpoint                                       | Description                                                   |
|:-------|:-----------------------------------------------|:--------------------------------------------------------------|
| GET    | `/api/contacts/:instanceId`                    | List the contacts by name. `search` filters by name or number |
| GET    | `/api/contacts/:instanceId/export`             | Export all contacts. `format` is `xlsx` (default) or `csv`    |
| GET    | `/api/contacts/:instanceId/:jid`               | Get the details of a contact                                  |
| GET    | `/api/contacts/:instanceId/:jid/mutual-groups` | List the groups that the account shares with a contact        |

## Outbox Queue

Use the queue to send many messages with a pause between them. Your application adds messages, and the worker sends them. You need a running worker and a [worker configuration](#outbox-worker-configuration).

| Method | Endpoint                    | Description                                                         |
|:-------|:----------------------------|:--------------------------------------------------------------------|
| POST   | `/api/outbox/enqueue`       | Add one message (API key only)                                      |
| POST   | `/api/outbox/enqueue-batch` | Add up to 1000 messages (API key only)                              |
| GET    | `/api/outbox/status/:id`    | Get one message with its status                                     |
| GET    | `/api/outbox/messages`      | List messages, newest first. Filter with `application` and `status` |

```bash
curl -X POST http://localhost:2121/api/outbox/enqueue \
  -H "X-API-Key: hwa_your_api_key" \
  -H "Content-Type: application/json" \
  -d '{
    "destination": "+919000000000",
    "message": "Your order is on its way.",
    "application": "shop",
    "table_id": "order_12345"
  }'
```

The answer is `201` with `data.id_outbox`. A batch has the messages in the list `messages` and returns `data.ids` and `data.count`. `destination`, `application` and `table_id` can have at most 100 characters and `file` 8192. When one message of a batch is not valid, none is added, and the answer `400` names the field and the index of the message, starting at 0. Above the daily limit the answer is `429`.

| Field         | Required | Description                                                                                                                                                                                                                                    |
|:--------------|:---------|:-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `destination` | Yes      | Phone number, or the group ID for a configuration of the type `group`                                                                                                                                                                          |
| `message`     | Yes      | Text of the message, or the caption of the file                                                                                                                                                                                                |
| `application` | No       | Name that selects the worker configuration. Without it, only a configuration for all applications (`*`) sends the message. A comma is refused, because a configuration separates names with commas. A key with a fixed application replaces it |
| `table_id`    | No       | Your own reference. The callback returns it                                                                                                                                                                                                    |
| `file`        | No       | Public URL of a file. The configuration must allow media                                                                                                                                                                                       |
| `type`        | No       | Stored number, `1` by default. It has no effect on the sending                                                                                                                                                                                 |
| `priority`    | No       | Stored number. It does not change the order                                                                                                                                                                                                    |

| Status | Text         | Meaning                                                                        |
|:-------|:-------------|:-------------------------------------------------------------------------------|
| `0`    | `pending`    | Waits in the queue                                                             |
| `3`    | `processing` | A worker is sending it                                                         |
| `1`    | `sent`       | WhatsApp accepted it                                                           |
| `2`    | `failed`     | Not sent or not confirmed. `msg_error` has the reason. There is no new attempt |

## Outbox Worker Configuration

Each configuration runs as one worker. The worker process reads the configurations every 30 seconds, so a change needs no restart. A user can have at most 50 configurations, and an admin has no limit.

| Method | Endpoint                                   | Description                                                                                              |
|:-------|:-------------------------------------------|:---------------------------------------------------------------------------------------------------------|
| GET    | `/api/blast-outbox/configs`                | List the configurations                                                                                  |
| POST   | `/api/blast-outbox/configs`                | Create a configuration                                                                                   |
| GET    | `/api/blast-outbox/configs/:id`            | Get a configuration                                                                                      |
| PUT    | `/api/blast-outbox/configs/:id`            | Change a configuration                                                                                   |
| DELETE | `/api/blast-outbox/configs/:id`            | Delete a configuration                                                                                   |
| POST   | `/api/blast-outbox/configs/:id/toggle`     | Turn a configuration on or off with `{"enabled": true}` or `false`. Without a body the state is inverted |
| GET    | `/api/blast-outbox/available-circles`      | List the circles of your accounts                                                                        |
| GET    | `/api/blast-outbox/available-applications` | List the known application names                                                                         |

```json
{
  "worker_name": "Shop messages",
  "circle": "sales",
  "application": "shop",
  "message_type": "direct",
  "interval_min_seconds": 10,
  "interval_max_seconds": 30,
  "allow_media": true,
  "webhook_url": "https://example.com/charon-callback",
  "webhook_secret": "your-secret"
}
```

| Field                  | Description                                                                                                                                                                |
|:-----------------------|:---------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `application`          | One name, several names separated by commas, or `*` for all                                                                                                                |
| `circle`               | The worker sends from the accounts of this circle                                                                                                                          |
| `message_type`         | `direct` (default) for persons or `group` for groups                                                                                                                       |
| `interval_min_seconds` | Seconds between two messages, 10 by default. Answers call this field `interval_seconds`                                                                                    |
| `interval_max_seconds` | When it is larger than the minimum, each pause is a random value between the two. A value below the minimum gets `400`, except `0` for no maximum                          |
| `allow_media`          | Allow messages with a file. Without it such a message waits for another enabled configuration of yours that allows files for its application, and fails when there is none |
| `webhook_url`          | Receives the result of each message. See [Outbox callback](#outbox-callback)                                                                                               |
| `webhook_secret`       | Signs the callback. Answers never contain it. An update without this field keeps it, and an empty text removes it                                                          |

How a worker sends:

1. It takes the oldest pending message that its owner queued for one of its applications. A `direct` configuration takes only messages for a person, and a `group` configuration only messages for a group. A message waits in the queue until a matching configuration runs.
2. It selects the next connected account of the circle that has `used` turned on and that is assigned to the owner. This holds for an admin too: an account that an admin creates is assigned to them, and the Users page assigns other accounts.
3. It sends the message through the API and stores the result.
4. When the API does not answer or no account is connected, the message returns to the queue and waits without a time limit.
5. When WhatsApp does not answer the check whether the number is registered, the worker pauses for one minute and tries the message again. After 10 attempts the message fails.

A message that stays in `processing` for 10 minutes, for example after a crash, returns to the queue.

## Warming

A room runs a conversation. There are two types:

| `roomType`     | What happens                                                                                                   | Needs                             |
|:---------------|:---------------------------------------------------------------------------------------------------------------|:----------------------------------|
| `BOT_VS_BOT`   | Two of your accounts send the lines of a script to each other                                                  | `WARMING_WORKER_ENABLED=true`     |
| `HUMAN_VS_BOT` | Your account answers the person with the number `whitelistedNumber`, with the next line of a script or with AI | `WARMING_AUTO_REPLY_ENABLED=true` |

- A room sends real messages only with `sendRealMessage`. Without it, the room only writes its log.
- AI answers need `AI_ENABLED=true` and `aiEnabled` in the room. The room can have its own model, instructions, temperature and token limit. With `fallbackToScript` it uses the next line of the script when the AI gives no answer. The end of the script does not finish an AI room.
- A `BOT_VS_BOT` room waits `intervalMinSeconds` to `intervalMaxSeconds` between two lines (5 and 15 by default). A `HUMAN_VS_BOT` room waits `replyDelayMin` to `replyDelayMax` before an answer (10 and 60 by default).
- A `HUMAN_VS_BOT` room answers only what the person writes in the direct chat. Group messages, status posts, reactions, edits and deletions get no answer.
- An account can have only one active or paused `HUMAN_VS_BOT` room for a number. A second one is refused with `409`.
- A `BOT_VS_BOT` room pauses when the account that must send is not connected.
- A room runs with the rights of its owner. It pauses when the owner loses access to one of its WhatsApp accounts, becomes a viewer, or is deactivated or deleted. Until the owner has access again, nobody can start or change it, and the answer is `403`.

**Script lines.** A line belongs to `ACTOR_A` (the sender account of the room) or `ACTOR_B`. A line has at most 65536 characters, as a WhatsApp message. Write variants as `{Hello|Hi|Hey}`, also inside each other. These variables are replaced when the line is sent:

| Variable          | Example                                           |
|:------------------|:--------------------------------------------------|
| `{TIME_GREETING}` | `Good morning`                                    |
| `{DAY_NAME}`      | `Monday`                                          |
| `{DATE}`          | `5 Januari 2027` (the month names are Indonesian) |

**Templates.** A template holds example lines for a category. `lines/generate` fills a script with up to 100 lines from a random template of the category. It does not use AI.

| Method | Endpoint                                        | Description                                                  |
|:-------|:------------------------------------------------|:-------------------------------------------------------------|
| GET    | `/api/warming/rooms`                            | List the rooms. Filter with `status`                         |
| POST   | `/api/warming/rooms`                            | Create a room                                                |
| GET    | `/api/warming/rooms/:id`                        | Get a room                                                   |
| PUT    | `/api/warming/rooms/:id`                        | Change a room. A missing field keeps its value               |
| DELETE | `/api/warming/rooms/:id`                        | Delete a room                                                |
| PATCH  | `/api/warming/rooms/:id/status`                 | Set `status` to `ACTIVE`, `PAUSED`, `STOPPED` or `FINISHED`  |
| POST   | `/api/warming/rooms/:id/restart`                | Start the script from its first line                         |
| GET    | `/api/warming/scripts`                          | List the scripts. Filter with `q` and `category`             |
| POST   | `/api/warming/scripts`                          | Create a script                                              |
| GET    | `/api/warming/scripts/:id`                      | Get a script                                                 |
| PUT    | `/api/warming/scripts/:id`                      | Change a script                                              |
| DELETE | `/api/warming/scripts/:id`                      | Delete a script                                              |
| GET    | `/api/warming/scripts/:scriptId/lines`          | List the lines                                               |
| POST   | `/api/warming/scripts/:scriptId/lines`          | Add a line                                                   |
| GET    | `/api/warming/scripts/:scriptId/lines/:id`      | Get a line                                                   |
| PUT    | `/api/warming/scripts/:scriptId/lines/:id`      | Change a line                                                |
| DELETE | `/api/warming/scripts/:scriptId/lines/:id`      | Delete a line                                                |
| POST   | `/api/warming/scripts/:scriptId/lines/generate` | Create lines from a template with `lineCount` and `category` |
| PUT    | `/api/warming/scripts/:scriptId/lines/reorder`  | Change the order of the lines                                |
| GET    | `/api/warming/templates`                        | List the templates. Filter with `category`                   |
| POST   | `/api/warming/templates`                        | Create a template                                            |
| GET    | `/api/warming/templates/:id`                    | Get a template                                               |
| PUT    | `/api/warming/templates/:id`                    | Change a template                                            |
| DELETE | `/api/warming/templates/:id`                    | Delete a template                                            |
| GET    | `/api/warming/logs`                             | List the sent lines. Filter with `roomId` and `status`       |
| GET    | `/api/warming/logs/:id`                         | Get a log entry                                              |

## WebSocket Events

| Endpoint                  | Login              | Events                                                                                           |
|:--------------------------|:-------------------|:-------------------------------------------------------------------------------------------------|
| `/ws`                     | Session            | System events of all instances that you can access. A viewer gets only `INSTANCE_STATUS_CHANGED` |
| `/api/listen/:instanceId` | Session or API key | Incoming messages and system events of one instance, which must be connected                     |

Use `wss://` when the server uses HTTPS. A browser can connect only from an origin in `CORS_ALLOW_ORIGINS`. The server sends a ping every 5 minutes and closes a connection that does not answer for 15 minutes. A user can have at most 50 open connections on `/ws` and 50 for each instance on `/api/listen`. The server closes a further one with the code `1013`.

Every event has the same form:

```json
{
  "event": "incoming_message",
  "timestamp": "2027-01-01T12:00:00Z",
  "data": {
    "instance_id": "INSTANCE_ID",
    "from": "919000000000@s.whatsapp.net",
    "chat": "919000000000@s.whatsapp.net",
    "from_me": false,
    "message": "Hello!",
    "timestamp": 1798804800,
    "is_group": false,
    "message_id": "3EB0ABC123DEF456",
    "push_name": "Customer"
  }
}
```

`from` is the person who wrote the message. `chat` is the address for an answer: the group of a group message, else the person.

When a person corrects a sent message, the event also has `edited_message_id`, the `message_id` of the corrected message. `message` is then the new text. It is empty when WhatsApp does not let Charon read the correction. Accept a correction only when `from` names the same person as in the first message.

| Event                     | Meaning                                                                                              |
|:--------------------------|:-----------------------------------------------------------------------------------------------------|
| `incoming_message`        | A message arrived. Needs `CHARON_ENABLE_WEBSOCKET_INCOMING_MSG=true` and comes only on `/api/listen` |
| `QR_GENERATED`            | A new QR code in `qr_data`, valid until `expires_at`                                                 |
| `QR_SUCCESS`              | The account is linked                                                                                |
| `QR_TIMEOUT`              | Nobody scanned the QR code in time                                                                   |
| `QR_CANCELLED`            | The QR code login was cancelled                                                                      |
| `INSTANCE_STATUS_CHANGED` | The account is now `online`, `logged_out`, or `disconnected` because WhatsApp refused it             |
| `INSTANCE_ERROR`          | The QR code login failed                                                                             |
| `warming_message`         | A line of a warming room, with the status `SUCCESS`, `FAILED`, `PAUSED` or `FINISHED`                |

## Webhooks

### Incoming messages

Set `CHARON_ENABLE_WEBHOOK=true`, then set the URL for each instance:

```bash
curl -X POST http://localhost:2121/api/instances/INSTANCE_ID/webhook-setconfig \
  -H "X-API-Key: hwa_your_api_key" \
  -H "Content-Type: application/json" \
  -d '{"url": "https://example.com/whatsapp", "secret": "your-secret"}'
```

Without `secret` Charon keeps the stored secret or creates one. The answer contains it in `data.secret`. The URL must be public; Charon refuses private and local addresses.

`GET /api/instances` returns the current URL in `webhookUrl`, except to a viewer. An empty `url` removes the webhook and its secret. A webhook stays when the user who set it loses the access to the instance, so check it after you remove an access.

Charon sends the `incoming_message` event from the [previous section](#websocket-events) as a `POST` request. It waits 5 seconds for the answer. After a connection error or a status of 500 or above it tries again after 1, 5 and 30 seconds, then it stops. The same message can therefore arrive twice. Use `data.message_id` to ignore the second one. Enter the final address of your server, because a `301`, `302` or `303` redirect drops the message and is not followed.

Messages that arrived while the account was offline come after the reconnect. `data.timestamp` is the time when the person sent the message.

### Check the signature

A webhook with a secret has two headers:

| Header               | Value                                                                                          |
|:---------------------|:-----------------------------------------------------------------------------------------------|
| `X-Charon-Timestamp` | Time of the signature in Unix seconds                                                          |
| `X-Charon-Signature` | HMAC-SHA256 in hex over the timestamp, a dot and the raw request body, with your secret as key |

```python
import hashlib
import hmac
import time


def is_valid(headers, body: bytes, secret: str) -> bool:
    timestamp = headers["X-Charon-Timestamp"]
    if abs(time.time() - int(timestamp)) > 300:
        return False
    expected = hmac.new(secret.encode(), timestamp.encode() + b"." + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, headers["X-Charon-Signature"])
```

All attempts for a message have the same timestamp and signature. Only an attempt after a restart of Charon has new ones.

### Restarts

Charon stores each message for a webhook in the database until it is delivered or given up. When Charon stops before that, it continues within about 90 seconds after the next start, with the current URL and secret. It can then send a message a second time.

### Outbox callback

The worker reports each sent or failed message to the `webhook_url` of its configuration. It uses the same signature and waits 10 seconds for the answer. It does not repeat a callback that failed, so read `GET /api/outbox/status/:id` when a callback is missing. A callback that a [restart](#restarts) interrupted is sent again; use `data.id_outbox` to ignore a second one.

```json
{
  "event": "outbox.processed",
  "timestamp": "2027-01-01T12:00:00Z",
  "data": {
    "id_outbox": 42,
    "status": 1,
    "status_text": "success",
    "destination": "+919000000000",
    "from_number": "919000000001",
    "application": "shop",
    "table_id": "order_12345",
    "error_msg": ""
  }
}
```

A failed message has the status `2`, the text `failed` and the reason in `error_msg`.

## Administration

These routes need the role `admin`, except the three marked with "all roles".

| Method | Endpoint                                     | Description                                                                                     |
|:-------|:---------------------------------------------|:------------------------------------------------------------------------------------------------|
| GET    | `/api/admin/stats`                           | Get the number of users, instances, active rooms and workers                                    |
| GET    | `/api/admin/users`                           | List the users. Filter with `search` and `role`                                                 |
| POST   | `/api/admin/users`                           | Create a user with `username`, `email`, `password` and optionally `full_name` and `role`        |
| GET    | `/api/admin/users/:id`                       | Get a user                                                                                      |
| PATCH  | `/api/admin/users/:id`                       | Change `role`, `is_active` or `full_name`                                                       |
| DELETE | `/api/admin/users/:id`                       | Delete a user                                                                                   |
| GET    | `/api/admin/users/:id/instances`             | List the instances of a user                                                                    |
| POST   | `/api/admin/users/:id/instances`             | Give a user access to the instance in `instanceId`                                              |
| DELETE | `/api/admin/users/:id/instances/:instanceId` | Remove the access                                                                               |
| GET    | `/api/files`                                 | List a directory of the uploads. `path` selects it                                              |
| DELETE | `/api/files`                                 | Delete the file in `path`                                                                       |
| GET    | `/api/system/identity`                       | Get the company details and logos (all roles)                                                   |
| POST   | `/api/system/identity`                       | Change them with a form: `company_name` and the other text fields, `logo`, `second_logo`, `ico` |
| GET    | `/api/system/phone-config`                   | Get the default phone region (all roles)                                                        |
| POST   | `/api/system/phone-config`                   | Change it with `default_region`                                                                 |
| GET    | `/api/system/sso`                            | Get the SSO settings without the client secret                                                  |
| POST   | `/api/system/sso`                            | Replace the SSO settings. Needs a session, so an API key gets `403`                             |
| GET    | `/api/system/mcp`                            | Get the switches and addresses of the MCP servers (all roles)                                   |
| POST   | `/api/system/mcp`                            | Change `user_enabled` or `admin_enabled`. Needs a session, so an API key gets `403`             |

An admin cannot delete, deactivate or demote their own account. At least one active admin always remains. The warming scripts and templates of a deleted user go to the admin who deletes the user. The rooms stay without an owner, and only admins see them.

**Audit log.** The table `audit_logs` of the application database records logins, failed logins and logouts, and changes to users, access to instances, API keys, avatars, uploaded files, company details and the phone region, SSO and MCP settings. Each row has the user, the time, the IP address and the browser. The web UI and the API do not show this table.

## Health Check

`GET /health` needs no login. It answers `200` when all databases respond within 3 seconds, else `503`.

```json
{
  "success": true,
  "message": "WhatsApp API is running",
  "version": "v1.7.0",
  "commit": "abc1234",
  "build_date": "2027-01-01T12:00:00Z",
  "checks": { "app_db": "ok", "whatsmeow_db": "ok" }
}
```

`outbox_db` appears when the queue has its own database. Read `success` or the HTTP status, because `message` is always the same.

`GET /` shows the web UI to browsers and to the link previews of chat apps. Every other client gets the health check there, for monitors that use the old address.

## HTTP Caching and Search Engines

| Path                                                                      | `Cache-Control`                       | Validation      |
|:--------------------------------------------------------------------------|:--------------------------------------|:----------------|
| `/assets/*`                                                               | `public, max-age=31536000, immutable` | none            |
| Favicons, touch icon, `/og-image.png`, `/robots.txt`                      | `public, max-age=3600`                | weak ETag       |
| Pages of the web UI                                                       | `public, max-age=300`                 | weak ETag       |
| `/uploads/*`                                                              | `private, no-cache`                   | `Last-Modified` |
| `/`, `/health`, `/ws`, `/login`, `/logout`, `/auth/*`, `/api/*`, `/mcp/*` | `no-store`                            | none            |

Every error answer and every request other than `GET` and `HEAD` has `no-store`.

The web UI is a private panel. Every answer has `X-Robots-Tag: noindex`, so search engines do not list it. `robots.txt` blocks nothing, because a crawler must load a page to see this rule.

The files under `/uploads` are public for everyone who knows their address.

## Releases

A release changes the version in `VERSION`, `web/package.json` and `web/package-lock.json`, and the top heading of `CHANGELOG.md` (`## [x.y.z] - YYYY-MM-DD`). Run `make build`, then push the tag `vx.y.z`. The release workflow builds the archives and uses the section of `CHANGELOG.md` as the release notes. It fails when this section is missing.

A binary from the Makefile reports the version from git. A binary from a plain `go build` reads the `VERSION` file at startup.

## License

Charon is licensed under the [GNU General Public License v3.0](LICENSE). The binaries link `go.mau.fi/libsignal`, which is also GPL-3.0. Each release archive lists the licenses of all components in `THIRD_PARTY_LICENSES.txt`.

## Disclaimer

Charon is not connected to WhatsApp or Meta. It uses the unofficial WhatsApp Web protocol, and WhatsApp can block accounts that use it. The project is for education and research. Use it at your own risk.
