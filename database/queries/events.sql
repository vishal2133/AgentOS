-- name: RecordEvent :execrows
-- Caller holds the job lock. Use only stored state for public event metadata.
INSERT INTO run_events(run_id,sequence,kind,attempt,step)
SELECT j.run_id,1+coalesce((SELECT max(e.sequence) FROM run_events e WHERE e.run_id=j.run_id),0),
       coalesce(s.kind,j.status), j.attempts, s.sequence
FROM jobs j LEFT JOIN run_steps s ON s.run_id=j.run_id AND s.sequence=sqlc.arg(step_number)::int
WHERE j.run_id=sqlc.arg(run_id) AND (sqlc.arg(step_number)::int=0 OR s.sequence IS NOT NULL);

-- name: ReadEvents :many
SELECT e.sequence,e.kind,e.attempt,e.step,e.created_at
FROM run_events e JOIN agent_runs r ON r.id=e.run_id
WHERE e.run_id=$1 AND r.user_id=$2 AND e.sequence>sqlc.arg(cursor_seq)::int
ORDER BY e.sequence LIMIT 50;
