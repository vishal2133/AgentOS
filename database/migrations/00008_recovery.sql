-- +goose Up
CREATE INDEX jobs_expiring ON jobs(lease_until) WHERE status='running';
CREATE INDEX jobs_retry ON jobs(available_at,id) WHERE status='retry_wait';
CREATE TABLE job_failures (
    job_id uuid NOT NULL REFERENCES jobs(id),
    attempt integer NOT NULL,
    reason text NOT NULL CHECK (reason IN ('lease_expired','transient','rate_limit')),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    retry_at timestamptz,
    PRIMARY KEY(job_id,attempt)
);
GRANT SELECT, INSERT ON job_failures TO agentos_api;
GRANT UPDATE (available_at) ON jobs TO agentos_api;

-- +goose Down
REVOKE UPDATE (available_at) ON jobs FROM agentos_api;
DROP TABLE job_failures;
DROP INDEX jobs_retry;
DROP INDEX jobs_expiring;
