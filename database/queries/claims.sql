-- name: ClaimNext :one
WITH candidate AS (
    SELECT j.id FROM jobs j JOIN agent_runs r ON r.id = j.run_id
    WHERE j.status IN ('queued','retry_wait') AND r.status=j.status AND j.available_at <= now()
    ORDER BY j.available_at, j.id
    LIMIT 1 FOR UPDATE OF j, r SKIP LOCKED
)
UPDATE jobs SET status='running', attempts=attempts+1, active_since=clock_timestamp(),
    worker_id=$1, fencing_token=fencing_token+1, lease_until=clock_timestamp()+interval '30 seconds'
WHERE jobs.id=(SELECT candidate.id FROM candidate)
RETURNING id, run_id, attempts, fencing_token, lease_until;

-- name: StartRun :one
UPDATE agent_runs SET status='running', started_at=coalesce(started_at,clock_timestamp())
WHERE id=$1 AND status IN ('queued','retry_wait')
RETURNING input, agent_snapshot;

-- name: FinishJob :one
UPDATE jobs SET status=sqlc.arg(outcome), lease_until=NULL
WHERE id=sqlc.arg(job_id) AND worker_id=sqlc.arg(worker_id)
    AND fencing_token=sqlc.arg(fencing_token) AND status='running'
    AND lease_until > clock_timestamp()
RETURNING run_id;

-- name: FinishRun :execrows
UPDATE agent_runs SET status=$1, completed_at=clock_timestamp(), result=$2
WHERE id=$3 AND status='running';
