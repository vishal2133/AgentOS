-- +goose Up
CREATE TABLE jarvis_devices (
 user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 access_hash bytea UNIQUE NOT NULL,
 refresh_hash bytea UNIQUE NOT NULL,
 access_until timestamptz NOT NULL,
 refresh_until timestamptz NOT NULL
);
GRANT SELECT, INSERT, UPDATE, DELETE ON jarvis_devices TO agentos_api;

-- +goose Down
DROP TABLE jarvis_devices;
