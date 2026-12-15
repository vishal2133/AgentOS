-- +goose Up
CREATE TABLE agents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 80),
    instructions text NOT NULL CHECK (length(btrim(instructions)) BETWEEN 1 AND 3000),
    provider text NOT NULL CHECK (provider = 'ollama'),
    model text NOT NULL CHECK (model = 'qwen3:4b'),
    max_iterations integer NOT NULL CHECK (max_iterations BETWEEN 1 AND 10),
    max_tool_calls integer NOT NULL CHECK (max_tool_calls BETWEEN 0 AND 15),
    timeout_seconds integer NOT NULL CHECK (timeout_seconds BETWEEN 1 AND 180),
    token_budget integer NOT NULL CHECK (token_budget BETWEEN 1 AND 32768),
    max_retries integer NOT NULL CHECK (max_retries BETWEEN 0 AND 3),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz
);
CREATE UNIQUE INDEX agents_active_name ON agents(user_id, lower(name)) WHERE archived_at IS NULL;
CREATE INDEX agents_active_list ON agents(user_id, created_at DESC, id) WHERE archived_at IS NULL;
GRANT SELECT, INSERT, UPDATE (name, instructions, provider, model, max_iterations,
    max_tool_calls, timeout_seconds, token_budget, max_retries, updated_at, archived_at)
    ON agents TO agentos_api;

-- +goose Down
DROP TABLE agents;
