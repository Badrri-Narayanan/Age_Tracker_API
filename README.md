# Age Tracker API

This is a GOLANG application which can be used to track Age of Users. This API uses Golang, Gin and PostgreSQL DB.

Each user registers an account and gets a **Customer Account Number (CAN)**. The people a user adds are stored under their CAN, and no user can read or add people under another CAN.

## Authentication

- Passwords are stored only as bcrypt hashes (cost 12). They must be 8-72 bytes.
- Logging in returns a signed JWT (HS256) access token. Its subject is the user's CAN.
- Send the token as `Authorization: Bearer <token>` on every `/customers/...` request.
- A request whose CAN in the path is not the token's CAN is refused with `403 Forbidden`.

## Endpoints

| Method | Path | Auth | Body | Success |
| --- | --- | --- | --- | --- |
| POST | `/auth/register` | none | `{"username", "password"}` | `201 {"can", "username"}` |
| POST | `/auth/login` | none | `{"username", "password"}` | `200 {"access_token", "token_type", "expires_in", "can", "username"}` |
| GET | `/customers/{can}/people` | Bearer | | `200 [{"id", "name", "date_of_birth", "age"}]` |
| POST | `/customers/{can}/people` | Bearer | `{"name", "date_of_birth": "YYYY-MM-DD"}` | `201 {"id", "name", "date_of_birth"}` |

Errors: `400` invalid input, `401` missing, invalid or expired token or bad credentials, `403` another user's CAN, `409` username taken or person already in your list.

The old `/people/all` and `/people/add` routes are gone.

```bash
curl -X POST localhost:8000/auth/register -H 'Content-Type: application/json' -d '{"username":"alice","password":"s3cret-pass"}'
curl -X POST localhost:8000/auth/login    -H 'Content-Type: application/json' -d '{"username":"alice","password":"s3cret-pass"}'
curl localhost:8000/customers/<can>/people -H 'Authorization: Bearer <access_token>'
```

## Configuration

| Variable | Required | Default | Meaning |
| --- | --- | --- | --- |
| `DATABASE_URL` | yes in production | local test DB | Postgres connection string |
| `JWT_SECRET` | yes | | At least 32 bytes. The server will not start without it. |
| `JWT_TTL` | no | `24h` | How long a login token lasts |
| `CACHE_TTL` | no | `10m` | How long reads are cached in memory. `0` turns the cache off. |
| `PORT` | no | `8000` | |

Run locally:

```bash
JWT_SECRET=$(openssl rand -hex 32) go run .
```

## Caching

Reads are served from an in-memory cache (`store/cached.go`, built on [otter](https://github.com/maypok86/otter)) that wraps the database store:

- Each customer's list of people is cached by their CAN, and user records by username, for `CACHE_TTL`. Each cache holds at most 10,000 entries; past that, otter evicts the entries least likely to be read again.
- Writes go straight to the database. When a write finishes, even if it failed, that customer's entry is dropped, so their next read comes from the database. The entry is dropped rather than refilled, so the cache never holds data the database didn't return.
- A read that started before a write finished can't put its outdated result in the cache: otter discards a value if the key is invalidated while it loads. Concurrent reads of the same key share one database query.
- Database errors and usernames that don't exist aren't cached, so a new registration can log in straight away.
- Ages are worked out on every request, so cached rows never show a stale age.

The cache lives in one process. That's fine while the API runs as a single instance and nothing else writes to the database. With two or more instances, one wouldn't see the other's writes until its entry expired: set `CACHE_TTL=0` or move to a shared cache such as Redis. Changes made directly in the database also appear only after `CACHE_TTL`.

## Database migrations

The schema is managed by versioned SQL migrations in `db/migrations`, applied automatically when the server starts, much like Flyway in Spring Boot. It uses [goose](https://github.com/pressly/goose).

- On startup the server connects to the database, applies any migrations it has not applied before, in version order, and only then starts serving. If a migration fails, that migration is rolled back and the server does not start.
- Applied versions are recorded in the `goose_db_version` table, so a restart with nothing new is a no-op.
- The migration files are built into the binary, so nothing extra needs to be deployed.

To change the schema, add a new file with the next number, for example `db/migrations/00004_add_person_notes.sql`:

```sql
-- +goose Up
ALTER TABLE people ADD COLUMN notes TEXT;
```

- Never edit a migration that has already run anywhere; add a new one instead.
- Wrap anything containing semicolons inside `$$ ... $$`, such as function bodies, in `-- +goose StatementBegin` and `-- +goose StatementEnd`.
- Migrations only go forward. To undo a change, write a new migration that reverses it.

The first three migrations also upgrade databases created before migrations existed, including ones upgraded by hand with the old `DbSchema` scripts. People created before multi-user support have no owner, so nobody sees them. To keep them, register through the API and run, with your CAN:

```sql
UPDATE people SET can = '<your CAN>' WHERE can IS NULL;
```

### Testing migrations

The migration tests need a Postgres server and a user that can create databases. They skip when `TEST_DATABASE_URL` is not set.

```bash
docker run -d --rm --name pg-test -e POSTGRES_PASSWORD=pw -p 55432:5432 postgres:16-alpine
TEST_DATABASE_URL='postgres://postgres:pw@localhost:55432/postgres?sslmode=disable' go test ./db/
```

## Deployment

The API is hosted on [Render](https://render.com) (free web service) using the `render.yaml` Blueprint, backed by a free Postgres database on [Neon](https://neon.tech).

1. Create a Neon project. There is no need to run any SQL: the server creates and upgrades the schema itself on startup.
2. In Render, choose **New > Blueprint**, select this repository, and paste the Neon connection string as `DATABASE_URL` when prompted. Render generates `JWT_SECRET` for you.
3. Every push to `main` redeploys automatically.

Free Render services sleep after 15 minutes without traffic, so the first request after a pause can take up to a minute.
