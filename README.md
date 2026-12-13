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
| `PORT` | no | `8000` | |

Run locally:

```bash
JWT_SECRET=$(openssl rand -hex 32) go run .
```

## Database

- New database: run `DbSchema/schema.sql`, then `DbSchema/stored_procedure.sql`.
- Existing single-user database: run `DbSchema/migrations/001_multi_user.sql`, then `DbSchema/stored_procedure.sql`. Existing people have no owner afterwards, so nobody sees them. The end of the migration file shows how to assign them to your CAN or delete them.

## Deployment

The API is hosted on [Render](https://render.com) (free web service) using the `render.yaml` Blueprint, backed by a free Postgres database on [Neon](https://neon.tech).

1. Create a Neon project and run the database scripts above in its SQL editor.
2. In Render, choose **New > Blueprint**, select this repository, and paste the Neon connection string as `DATABASE_URL` when prompted. Render generates `JWT_SECRET` for you.
3. Every push to `main` redeploys automatically.

Free Render services sleep after 15 minutes without traffic, so the first request after a pause can take up to a minute.
