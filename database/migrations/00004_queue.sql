-- +goose Up
ALTER TABLE agents ADD CONSTRAINT agents_owner_id UNIQUE (user_id, id);

CREATE TABLE agent_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    FOREIGN KEY (user_id, agent_id) REFERENCES agents(user_id, id),
    idempotency_key text CHECK (length(idempotency_key) BETWEEN 1 AND 128),
    UNIQUE (user_id, idempotency_key),
    input jsonb NOT NULL CHECK (jsonb_typeof(input) = 'object'),
    agent_snapshot jsonb NOT NULL CHECK (jsonb_typeof(agent_snapshot) = 'object'),
    status text NOT NULL DEFAULT 'queued' CHECK (status IN
        ('queued','running','waiting_approval','retry_wait','completed','failed','cancelled')),
    result jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    completed_at timestamptz
);
CREATE INDEX agent_runs_history ON agent_runs(user_id, created_at DESC, id);

CREATE TABLE jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL UNIQUE REFERENCES agent_runs(id),
    status text NOT NULL DEFAULT 'queued' CHECK (status IN
        ('queued','running','waiting_approval','retry_wait','completed','failed','cancelled')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    available_at timestamptz NOT NULL DEFAULT now(),
    worker_id text,
    lease_until timestamptz,
    fencing_token bigint NOT NULL DEFAULT 0 CHECK (fencing_token >= 0)
);
CREATE INDEX jobs_ready ON jobs(available_at, id) WHERE status = 'queued';

GRANT SELECT, INSERT (user_id, agent_id, idempotency_key, input, agent_snapshot)
    ON agent_runs TO agentos_api;
GRANT SELECT, INSERT (run_id) ON jobs TO agentos_api;

-- +goose Down
DROP TABLE jobs;
DROP TABLE agent_runs;
ALTER TABLE agents DROP CONSTRAINT agents_owner_id;
