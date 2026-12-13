CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    can VARCHAR(16) NOT NULL UNIQUE,
    username VARCHAR(50) NOT NULL UNIQUE,
    password_hash VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE people (
    id BIGSERIAL PRIMARY KEY,
    can VARCHAR(16) NOT NULL REFERENCES users(can) ON DELETE CASCADE,
    name VARCHAR(200) NOT NULL,
    date_of_birth TIMESTAMP NOT NULL,
    CONSTRAINT people_can_name_key UNIQUE (can, name)
);
