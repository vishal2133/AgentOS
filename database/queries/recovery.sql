-- name: Heartbeat :execrows
UPDATE jobs SET lease_until=clock_timestamp()+interval '30 seconds'
WHERE id=$1 AND worker_id=$2 AND fencing_token=$3 AND status='running'
AND lease_until>clock_timestamp()
AND active_since + interval '200 seconds' > clock_timestamp();

-- name: LockExpired :many
SELECT j.id FROM jobs j JOIN agent_runs r ON r.id=j.run_id
WHERE j.status='running' AND r.status='running' AND j.lease_until<=clock_timestamp()
ORDER BY j.lease_until,j.id LIMIT 16 FOR UPDATE OF j,r SKIP LOCKED;

-- name: LockRetry :one
SELECT j.id FROM jobs j JOIN agent_runs r ON r.id=j.run_id
WHERE j.id=$1 AND j.worker_id=$2 AND j.fencing_token=$3 AND j.status='running'
AND r.status='running' AND j.lease_until>clock_timestamp()
AND (SELECT s.kind='retry' AND s.fencing_token=j.fencing_token
     AND (s.payload->'usage'->>'retries')::int BETWEEN 1 AND (r.agent_snapshot->'limits'->>'max_retries')::int
     AND (s.payload->'usage'->>'iterations')::int < (r.agent_snapshot->'limits'->>'max_iterations')::int
     FROM run_steps s WHERE s.run_id=j.run_id ORDER BY s.sequence DESC LIMIT 1)
FOR UPDATE OF j,r;

-- name: RecoverJob :one
-- Caller holds both job and run locks. Queue time does not spend execution budget.
WITH failure AS (
    INSERT INTO job_failures(job_id,attempt,reason,retry_at)
    SELECT src.id,src.attempts,sqlc.arg(reason)::text,
           CASE WHEN src.attempts<4 THEN clock_timestamp()+interval '2 seconds'*(1 << (src.attempts-1)) END
    FROM jobs src WHERE src.id=sqlc.arg(job_id) AND src.status='running'
    RETURNING job_id,retry_at,reason
), changed AS (
    UPDATE jobs j SET status=CASE WHEN f.retry_at IS NULL THEN 'failed' ELSE 'retry_wait' END,
        available_at=coalesce(f.retry_at,clock_timestamp()), worker_id=NULL,lease_until=NULL,
        active_since=NULL, fencing_token=j.fencing_token+1,
        spent_ms=greatest((SELECT max(s.elapsed_ms) FROM run_steps s WHERE s.run_id=j.run_id),
          j.spent_ms+greatest(0,ceil(extract(epoch FROM least(clock_timestamp(),j.lease_until)-j.active_since)*1000)::int))
    FROM failure f WHERE j.id=f.job_id
    RETURNING j.run_id,j.status,f.reason
)
UPDATE agent_runs r SET status=c.status,
    completed_at=CASE WHEN c.status='failed' THEN clock_timestamp() END,
    result=CASE WHEN c.status='failed' THEN jsonb_build_object('error','attempt_limit','cause',c.reason) END
FROM changed c WHERE r.id=c.run_id AND r.status='running'
RETURNING r.id;
