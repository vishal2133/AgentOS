-- +goose Up
GRANT UPDATE (status, attempts, worker_id, lease_until, fencing_token) ON jobs TO agentos_api;
GRANT UPDATE (status, started_at, completed_at, result) ON agent_runs TO agentos_api;

-- +goose Down
REVOKE UPDATE (status, started_at, completed_at, result) ON agent_runs FROM agentos_api;
REVOKE UPDATE (status, attempts, worker_id, lease_until, fencing_token) ON jobs FROM agentos_api;
