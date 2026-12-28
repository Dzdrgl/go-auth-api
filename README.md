# Go Auth API

A small authentication backend in Go: registration, login, rotating refresh sessions and avatar uploads.

**Stack:** Go, Gin, PostgreSQL (GORM, Goose migrations), Redis, S3-compatible storage, Swagger, Docker, GitHub Actions

## What it does

- **Short-lived access tokens** (JWT, 15 minutes) and refresh tokens that work only once
- **Reuse detection:** if an old refresh token is used again, the whole session is closed
- **Logout** closes the session and blocks its access token immediately
- **Refresh tokens are stored as hashes**, passwords with bcrypt
- **Rate limits** per IP address, which a forged `X-Forwarded-For` header cannot bypass
- **Avatar uploads** go straight from the client to storage through a signed URL, then size and type are checked
- **Audit log** of logins, failed logins, refreshes and logouts

## Run it

You need Docker.

```bash
cp .env.example .env   # fill in the empty values, e.g. with: openssl rand -hex 32
docker compose up -d --build
```

- API: `http://localhost:8080/api/v1`
- Swagger UI: `http://localhost:8080/docs/index.html`

## Endpoints

| Method | Path | Login needed | |
|---|---|---|---|
| POST | `/users` | | Register |
| GET | `/users/me` | yes | Current user |
| POST | `/auth/login` | | Get tokens |
| POST | `/auth/refresh` | | Swap the refresh token for new tokens |
| POST | `/auth/logout` | yes | Close this session |
| POST | `/users/avatar/upload-url` | yes | Get a signed upload URL |
| POST | `/users/avatar/confirm` | yes | Check and save the uploaded avatar |
| DELETE | `/users/avatar` | yes | Remove the avatar |

`GET /healthz` reports the state of PostgreSQL and Redis.

## Tests

The API tests run against a real PostgreSQL and Redis, and are skipped if these are not set:

```bash
TEST_DATABASE_URL="postgres://..." TEST_REDIS_ADDR="localhost:6379" go test ./...
```

Use an empty database. CI starts both services for every push.

## Structure

```
cmd/api            entry point
db/migrations      SQL migrations
internal/app       configuration, database, Redis, storage, HTTP server
internal/middleware   JWT check, rate limit, logging
internal/modules   auth and user features
internal/router    routes and API tests
```

## License

MIT
