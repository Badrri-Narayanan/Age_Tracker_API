-- The original single-user table. IF NOT EXISTS lets this run as a no-op on databases created before migrations existed.
-- +goose Up
CREATE TABLE IF NOT EXISTS people (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(200) NOT NULL UNIQUE,
    date_of_birth TIMESTAMP NOT NULL
);
