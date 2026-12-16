-- name: ListApprovals :many
SELECT p.id,p.run_id,r.agent_id,r.status AS run_status,p.sequence,p.tool_name,p.version,p.arguments,p.status,
       p.created_at,p.expires_at,p.decided_by,p.decided_at,p.consumed_at,p.expired_at
FROM pending_tool_actions p JOIN agent_runs r ON r.id=p.run_id
WHERE r.user_id=$1 AND (sqlc.arg(filter_status)::text='' OR p.status=sqlc.arg(filter_status))
ORDER BY p.created_at DESC,p.id DESC LIMIT 50 OFFSET sqlc.arg(skip_rows)::int;

-- name: LockDecision :one
SELECT p.id,p.run_id,p.status,p.sequence,p.tool_name,p.version,p.arguments,
       j.status AS job_status,r.status AS run_status,
       (r.agent_snapshot->'limits'->>'max_tool_calls')::int AS budget
FROM jobs j JOIN agent_runs r ON r.id=j.run_id
JOIN pending_tool_actions p ON p.run_id=r.id
WHERE p.id=$1 AND r.user_id=$2 FOR UPDATE OF j,r,p;

-- name: DecideApproval :execrows
WITH decision AS (
 UPDATE pending_tool_actions p SET status=sqlc.arg(decision)::text,
 decided_at=clock_timestamp(),decided_by=sqlc.arg(actor)::uuid
 WHERE p.id=sqlc.arg(id) AND p.status='pending' AND p.expires_at>clock_timestamp()
 RETURNING p.run_id,p.status
), changed AS (
 UPDATE jobs j SET status=CASE WHEN d.status='approved' THEN 'queued' ELSE 'failed' END,
 available_at=clock_timestamp()
 FROM decision d WHERE j.run_id=d.run_id AND j.status='waiting_approval'
 RETURNING j.run_id,j.status
)
UPDATE agent_runs r SET status=c.status,
 completed_at=CASE WHEN c.status='failed' THEN clock_timestamp() END,
 result=CASE WHEN c.status='failed' THEN '{"error":"approval_denied"}'::jsonb END
FROM changed c WHERE r.id=c.run_id AND r.status='waiting_approval';

-- name: OpenAction :one
SELECT p.id FROM pending_tool_actions p WHERE p.run_id=$1 AND p.status IN ('pending','approved')
FOR UPDATE;

-- name: ConsumeApproval :execrows
UPDATE pending_tool_actions SET status='consumed',consumed_at=clock_timestamp()
WHERE id=$1 AND run_id=$2 AND sequence=$3 AND tool_name=$4 AND version=$5 AND arguments=sqlc.arg(args)::jsonb
AND status='approved' AND expires_at>clock_timestamp();

-- name: ExpireApprovals :many
WITH due AS (
 SELECT p.id FROM jobs j JOIN agent_runs r ON r.id=j.run_id
 JOIN pending_tool_actions p ON p.run_id=j.run_id
 WHERE p.status IN ('pending','approved') AND p.expires_at<=clock_timestamp()
 ORDER BY p.expires_at LIMIT 32 FOR UPDATE OF j,r,p SKIP LOCKED
), expired AS (
 UPDATE pending_tool_actions p SET status='expired',expired_at=clock_timestamp()
 FROM due d WHERE p.id=d.id RETURNING p.run_id
), failed AS (
 UPDATE jobs j SET status='failed',worker_id=NULL,lease_until=NULL,active_since=NULL,
 fencing_token=j.fencing_token+1 FROM expired e WHERE j.run_id=e.run_id
 AND j.status IN ('waiting_approval','queued','running','retry_wait') RETURNING j.run_id
)
UPDATE agent_runs r SET status='failed',result='{"error":"approval_expired"}'::jsonb,
 completed_at=clock_timestamp() FROM failed f WHERE r.id=f.run_id RETURNING r.id;
