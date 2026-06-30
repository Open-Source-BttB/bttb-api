# BTTB AI API

Production-grade backend service built with Go and Gin, with PostgreSQL,
background jobs, chat capabilities, survey flows, email delivery/tracking, and
AI-powered features.

## Important Note

By using this code, you agree to use it for **Christian purposes** only.

## Quick Start

### 1) Prerequisites

- Go 1.25+
- Docker + Docker Compose
- PostgreSQL 17+ (or run via Compose)

### 2) Configure environment

```bash
cp .env.example .env
```

Update `.env` values for your local setup.

### 3) Start dependencies

```bash
docker compose up -d bttb-db bttb-s3 bttb-s3-init
```

### 4) Run migrations

```bash
go run db/migrate/main.go -up
```

### 5) Start the API

```bash
go run .
```

The API starts on `APP_PORT` (default `:8001`).

## Environment

Set these env vars for DB connection and behavior:

- `DB_USER`, `DB_PASSWORD`, `DB_HOST`, `DB_NAME`
- `DB_SSL_MODE` (defaults: `require` in production, `disable` otherwise)
- `APP_ENV` (e.g. `development`, `production`)
- `DB_MIGRATIONS_PATH` (optional; default `file://db/migrations`)
- `JWT_SECRET` (required)
- `GUEST_TOKEN_SECRET` (required)
- `UNSUBSCRIBE_TOKEN_SECRET` (required)

### Database Migrations

Migrations live in `db/migrations`. We support both:

- Programmatic migrations (on app start) via `db.InitDB()`
- Standalone migration command at `db/migrate/main.go`

#### Install golang-migrate CLI (Linux/WSL)

Option A: Prebuilt binary

```bash
curl -L https://github.com/golang-migrate/migrate/releases/download/v4.16.2/migrate.linux-amd64.tar.gz | tar -xz
sudo mv migrate.linux-amd64 /usr/local/bin/migrate
sudo chmod +x /usr/local/bin/migrate
migrate -version
```

Option B: Go install

```bash
go install github.com/golang-migrate/migrate/v4/cmd/migrate@v4.16.2
echo 'export PATH="$(go env GOPATH)/bin:$PATH"' >> ~/.bashrc && source ~/.bashrc
migrate -version
```

Note: If running `migrate` prompts to install `python3-migrate`, your shell is resolving a different tool named "migrate". Use the full path to the Go binary or rename it, e.g. `sudo mv /usr/local/bin/migrate /usr/local/bin/gomigrate` and use `gomigrate` instead.

#### Create a new migration

```bash
migrate create -ext sql -dir db/migrations -seq descriptive_name
# produces db/migrations/00000x_descriptive_name.up.sql and .down.sql
```

#### Apply migrations with CLI

```bash
migrate -path db/migrations -database "postgres://DB_USER:DB_PASSWORD@DB_HOST:5432/DB_NAME?sslmode=disable" up
migrate -path db/migrations -database "postgres://..." down 1
```

#### Apply migrations programmatically (on app start)

`db.InitDB()` runs `runMigrations()` automatically. Configure path with `DB_MIGRATIONS_PATH` (default `file://db/migrations`).

#### Standalone migrate runner

```bash
# Up all pending
go run db/migrate/main.go -up

# Down one step
go run db/migrate/main.go -down

# Custom path (optional)
go run db/migrate/main.go -up -path file://db/migrations
```

### Seeding

Seed scripts live under `db/seed/`.

```bash
go run ./db/seed
```

Selective seeds

- Run a specific seed via `-only` flag (registered in `db/seed/main.go`):

```bash
go run db/seed/main.go -only=surveys
```

Add a new seed

1) Create a new file in `db/seed/` (e.g., `seeds_users.go`) and add a function:

```go
// db/seed/seeds_users.go
package main

import "database/sql"

func seedUsers(tx *sql.Tx) error {
    // insert seed rows using tx.Exec/QueryRow
    return nil
}
```

2) Register it in `db/seed/main.go` alongside existing seeds:

```go
runSeed("users", seedUsers)
```

Now you can run all seeds or only users:

```bash
go run ./db/seed       # all registered seeds
go run ./db/seed -only=users
go run ./db/seed -only=ais
```

#### Dev-only workout backfill (UI load testing)

Fills missing `workouts` rows from `2025-09-01` through `2026-05-29` using the same naming pattern as existing rows (`Workout YYYY-MM-DD`, `workoutYYYYMMDD`) and rotates `playlist_id` from playlists already in the database. Skips days that already have a workout. **Panics when `APP_ENV=production`.**

```bash
go run ./cmd/seed_workouts -dry-run   # preview
go run ./cmd/seed_workouts            # insert missing days
```

### Surveys Feature

- Tables: `surveys`, `survey_questions` (with `order_index`, `type`, `required`), `survey_question_options` (with `order_index`), `survey_taken`, `survey_taken_answers`.
- Incremental answers saved per question; resume via `last_answered_question_id`; progress computed as answered/total.

### Running

1) Ensure DB is running and env vars are set.
2) Run migrations (any method above).
3) Start the server from your main application entrypoint.


### Email (SES)

Set `MAIL_DRIVER=ses` to send via AWS SES. The SDK uses instance role credentials automatically on AWS. Configure:

- `MAIL_FROM_ADDRESS` (verified in SES)
- Optional region overrides: `MAIL_AWS_REGION` or `AWS_REGION`

### Email Reporting

The email system supports per-recipient tracking and admin reporting for campaigns and the legacy daily email flow.

Key runtime pieces:

- `GET /p/o/:token` serves the open-tracking pixel
- `GET /p/c/:token/:linkId` resolves tracked click redirects
- `POST /integrations/aws-ses/events` ingests SES delivery/bounce/complaint events via SNS
- `GET /emails/:id/report*` exposes super-admin reporting endpoints

Required / recommended env vars:

- `MAIL_AWS_CONFIG_SET` for SES event publishing
- `AWS_SNS_TOPIC_ARN` to optionally validate the SNS topic source
- `SES_TRACKING_BASE_URL` to override the public tracking host (defaults to `APP_URL_API`)
- `EMAIL_EVENT_BUFFER_SIZE` to size the in-process event buffer
- `EMAIL_EVENT_FLUSH_INTERVAL_MS` to control batch flush cadence
- `EMAIL_EVENT_FLUSH_THRESHOLD` to flush early when batches get large
- `EMAIL_TRACKING_LRU_SIZE` to size the hot lookup caches for pixel/click routes

The event ingest path is asynchronous by design: pixel/click/SNS handlers enqueue lightweight events and return immediately, while a background flusher batches inserts into `email_events` and conditional first-seen updates into `email_sends`.

### Audio Transcription (SSE)

- Endpoint: `POST /audio/transcriptions/stream` (authenticated)
- Accepts `multipart/form-data` with field `file` (audio)
- Streams Server-Sent Events: `started` → `delta` → `done`
- Requires `OPENAI_API_KEY` in environment

Example curl:

```bash
curl -N -H "Authorization: Bearer $TOKEN" \
  -H "Accept: text/event-stream" \
  -F file=@speech.mp3 \
  $HOST/audio/transcriptions/stream
```

## Open Source & Community

- License: [MIT](LICENSE)
- Contributing Guide: [CONTRIBUTING.md](CONTRIBUTING.md)
- Code of Conduct: [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- Security Policy: [SECURITY.md](SECURITY.md)

### Technical Support & Further Development

For technical support, content questions, or if you want to develop further on
this app, contact [Justin Manes on LinkedIn](https://www.linkedin.com/in/justinmanes/).

