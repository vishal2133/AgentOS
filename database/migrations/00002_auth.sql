-- +goose Up
CREATE TABLE operator_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id uuid NOT NULL REFERENCES users(id),
    expires_at timestamptz NOT NULL
);
CREATE INDEX operator_sessions_expiry ON operator_sessions(expires_at);
ALTER TABLE api_keys ADD COLUMN name text NOT NULL DEFAULT 'unnamed'
    CHECK (length(btrim(name)) BETWEEN 1 AND 80);
GRANT SELECT, INSERT, DELETE ON operator_sessions TO agentos_api;
REVOKE UPDATE ON users FROM agentos_api;

-- +goose Down
GRANT UPDATE ON users TO agentos_api;
ALTER TABLE api_keys DROP COLUMN name;
DROP TABLE operator_sessions;
