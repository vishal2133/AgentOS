-- name: ReadSteps :many
SELECT sequence, kind, payload, elapsed_ms, created_at FROM run_steps
WHERE run_id=$1 ORDER BY sequence;

-- name: SaveStep :execrows
INSERT INTO run_steps(run_id, sequence, fencing_token, kind, payload, elapsed_ms)
SELECT j.run_id, sqlc.arg(seq)::integer, j.fencing_token, sqlc.arg(kind)::text, sqlc.arg(payload)::jsonb,
       j.spent_ms + greatest(0,ceil(extract(epoch from clock_timestamp()-j.active_since)*1000)::int)
FROM jobs j WHERE j.run_id=sqlc.arg(run_id) AND j.status='running'
AND j.lease_until>clock_timestamp()
AND NOT EXISTS (SELECT 1 FROM pending_tool_actions p WHERE p.run_id=j.run_id AND p.status='approved')
AND sqlc.arg(seq)::integer=1+coalesce((SELECT max(s.sequence) FROM run_steps s WHERE s.run_id=j.run_id),0)
ON CONFLICT DO NOTHING;

-- name: ResumeJob :execrows
UPDATE jobs j SET status='queued', worker_id=NULL, lease_until=NULL, active_since=NULL,
    fencing_token=j.fencing_token+1, spent_ms=greatest(s.elapsed_ms,
    j.spent_ms+greatest(0,ceil(extract(epoch FROM least(clock_timestamp(),j.lease_until)-j.active_since)*1000)::int))
FROM run_steps s
WHERE j.run_id=sqlc.arg(run_id) AND j.status='running' AND s.run_id=j.run_id
AND s.sequence=sqlc.arg(seq) AND j.attempts < 64
AND (s.fencing_token=j.fencing_token OR j.lease_until<=clock_timestamp())
AND s.sequence=(SELECT max(x.sequence) FROM run_steps x WHERE x.run_id=j.run_id);

-- name: ResumeRun :execrows
UPDATE agent_runs SET status='queued' WHERE id=$1 AND user_id=$2 AND status='running';

-- name: LockResume :one
SELECT j.run_id FROM jobs j JOIN agent_runs r ON r.id=j.run_id
WHERE j.run_id=$1 AND r.user_id=$2 FOR UPDATE OF j,r;
