-- Every statement is idempotent because some databases already had parts of this applied by hand from the old DbSchema scripts.
-- People created before this migration have no owner (can IS NULL), so no user can see them.
-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    can VARCHAR(16) NOT NULL UNIQUE,
    username VARCHAR(50) NOT NULL UNIQUE,
    password_hash VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE people ADD COLUMN IF NOT EXISTS can VARCHAR(16) REFERENCES users(can) ON DELETE CASCADE;

ALTER TABLE people DROP CONSTRAINT IF EXISTS people_name_key;
ALTER TABLE people DROP CONSTRAINT IF EXISTS people_can_name_key;
ALTER TABLE people ADD CONSTRAINT people_can_name_key UNIQUE (can, name);
