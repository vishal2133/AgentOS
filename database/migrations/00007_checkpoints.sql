-- +goose Up
ALTER TABLE jobs ADD COLUMN active_since timestamptz,
    ADD COLUMN spent_ms integer NOT NULL DEFAULT 0 CHECK (spent_ms >= 0);
GRANT UPDATE (active_since, spent_ms) ON jobs TO agentos_api;

CREATE TABLE run_steps (
    run_id uuid NOT NULL REFERENCES agent_runs(id),
    sequence integer NOT NULL CHECK (sequence BETWEEN 1 AND 64),
    fencing_token bigint NOT NULL,
    kind text NOT NULL CHECK (kind IN ('model_started','retry','revision','tools','tool_result','final')),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object'),
    elapsed_ms integer NOT NULL CHECK (elapsed_ms >= 0),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (run_id, sequence)
);
GRANT SELECT, INSERT ON run_steps TO agentos_api;

-- +goose Down
DROP TABLE run_steps;
ALTER TABLE jobs DROP COLUMN spent_ms, DROP COLUMN active_since;
