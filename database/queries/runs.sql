-- name: LockActiveAgent :one
SELECT * FROM agents
WHERE id=$1 AND user_id=$2 AND archived_at IS NULL
FOR SHARE;

-- name: InsertRun :one
INSERT INTO agent_runs(user_id, agent_id, input, agent_snapshot, idempotency_key)
VALUES ($1,$2,$3,$4,$5)
ON CONFLICT (user_id, idempotency_key) DO NOTHING
RETURNING id, status;

-- name: Enqueue :exec
INSERT INTO jobs(run_id) VALUES ($1);

-- name: FindSubmission :one
SELECT id, status, (agent_id=$3 AND input=$4::jsonb) AS matches
FROM agent_runs WHERE user_id=$1 AND idempotency_key=$2;

-- name: RunStatus :one
SELECT id AS run_id, agent_id, status, created_at, started_at, completed_at
FROM agent_runs WHERE id=$1 AND user_id=$2;

-- name: RunResult :one
SELECT status, result FROM agent_runs WHERE id=$1 AND user_id=$2;
