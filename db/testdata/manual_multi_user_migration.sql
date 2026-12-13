-- Upgrades a single-user database (the original schema.sql) to multi-user.
-- Run this once, then run stored_procedure.sql again.

BEGIN;

CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    can VARCHAR(16) NOT NULL UNIQUE,
    username VARCHAR(50) NOT NULL UNIQUE,
    password_hash VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE people ADD COLUMN IF NOT EXISTS can VARCHAR(16) REFERENCES users(can) ON DELETE CASCADE;

-- Names only need to be unique within one customer's list now.
ALTER TABLE people DROP CONSTRAINT IF EXISTS people_name_key;
ALTER TABLE people ADD CONSTRAINT people_can_name_key UNIQUE (can, name);

COMMIT;

-- Existing rows have no owner (can IS NULL), so no user can see them.
-- To keep them, register through the API, then run with your CAN:
--   UPDATE people SET can = '<your CAN>' WHERE can IS NULL;
-- Or drop them:
--   DELETE FROM people WHERE can IS NULL;
-- Once no NULLs remain, lock the column down:
--   ALTER TABLE people ALTER COLUMN can SET NOT NULL;
