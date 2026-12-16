-- name: ClaimNext :one
WITH candidate AS (
    SELECT j.id FROM jobs j JOIN agent_runs r ON r.id = j.run_id
    WHERE j.status IN ('queued','retry_wait') AND r.status=j.status AND j.available_at <= now()
    AND NOT EXISTS (SELECT 1 FROM pending_tool_actions p WHERE p.run_id=j.run_id
        AND p.status='approved' AND p.expires_at<=clock_timestamp())
    ORDER BY j.available_at, j.id
    LIMIT 1 FOR UPDATE OF j, r SKIP LOCKED
)
UPDATE jobs SET status='running', attempts=attempts+1, active_since=clock_timestamp(),
    worker_id=$1, fencing_token=fencing_token+1, lease_until=clock_timestamp()+interval '30 seconds'
WHERE jobs.id=(SELECT candidate.id FROM candidate)
RETURNING id, run_id, attempts, fencing_token, lease_until, spent_ms;

-- name: StartRun :one
UPDATE agent_runs SET status='running', started_at=coalesce(started_at,clock_timestamp())
WHERE id=$1 AND status IN ('queued','retry_wait')
RETURNING input, agent_snapshot;

-- name: FinishJob :one
UPDATE jobs SET status=sqlc.arg(outcome), lease_until=NULL
WHERE jobs.id=sqlc.arg(job_id) AND jobs.worker_id=sqlc.arg(worker_id)
    AND jobs.fencing_token=sqlc.arg(fencing_token) AND jobs.status='running'
    AND lease_until > clock_timestamp()
    AND (sqlc.arg(outcome)::text='failed' OR EXISTS (
        SELECT 1 FROM agent_runs r WHERE r.id=jobs.run_id
        AND jobs.spent_ms+extract(epoch FROM clock_timestamp()-jobs.active_since)*1000
            < (r.agent_snapshot->'limits'->>'timeout_seconds')::int*1000
    ))
    AND (sqlc.arg(outcome)::text='failed' OR NOT EXISTS
        (SELECT 1 FROM pending_tool_actions p WHERE p.run_id=jobs.run_id AND p.status='approved'))
RETURNING jobs.run_id;

-- name: FinishRun :execrows
UPDATE agent_runs SET status=$1, completed_at=clock_timestamp(), result=$2
WHERE agent_runs.id=$3 AND agent_runs.status='running'
AND ($1::text='failed' OR (SELECT s.kind='final' AND s.payload=$2::jsonb
    FROM run_steps s WHERE s.run_id=agent_runs.id ORDER BY s.sequence DESC LIMIT 1));
