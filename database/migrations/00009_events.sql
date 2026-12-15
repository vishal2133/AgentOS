-- +goose Up
CREATE TABLE run_events (
    run_id uuid NOT NULL REFERENCES agent_runs(id),
    sequence integer NOT NULL CHECK (sequence > 0),
    kind text NOT NULL CHECK (kind IN ('queued','running','retry_wait','completed','failed',
        'model_started','revision','retry','tools','tool_result','final')),
    attempt integer NOT NULL CHECK (attempt >= 0),
    step integer,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (run_id,sequence),
    FOREIGN KEY (run_id,step) REFERENCES run_steps(run_id,sequence),
    UNIQUE (run_id,step)
);
-- Older runs have no reliable transition history. Seed only the observed state.
INSERT INTO run_events(run_id,sequence,kind,attempt)
SELECT run_id,1,status,attempts FROM jobs
WHERE status IN ('queued','running','retry_wait','completed','failed');
GRANT SELECT, INSERT ON run_events TO agentos_api;

-- +goose Down
DROP TABLE run_events;
