-- name: PolicyFacts :one
-- LockToolClaim already holds the agent lock shared with policy replacement.
SELECT r.user_id, a.user_id AS agent_owner, r.agent_id,
       (r.agent_snapshot->>'id')::uuid AS snapshot_agent,
       t.name, t.enabled, t.version, p.version AS live_version, g.version AS grant_version,
       p.require_approval AS live_gate, g.require_approval AS grant_gate,
       (r.agent_snapshot->'limits'->>'max_iterations')::int AS max_iterations,
       (r.agent_snapshot->'limits'->>'token_budget')::int AS token_budget,
       (r.agent_snapshot->'limits'->>'max_retries')::int AS max_retries,
       (SELECT count(*) FROM tool_calls c WHERE c.run_id=r.id) AS used
FROM agent_runs r
JOIN agents a ON a.id=r.agent_id AND a.archived_at IS NULL
JOIN run_tool_grants g ON g.run_id=r.id
JOIN tools t ON t.name=g.tool_name
JOIN agent_tool_policies p ON p.agent_id=a.id AND p.tool_name=t.name
WHERE r.id=$1 AND t.name=$2
FOR SHARE OF a,t;

-- name: PauseAction :execrows
WITH paused AS (
    UPDATE jobs SET status='waiting_approval', worker_id=NULL, lease_until=NULL,
        active_since=NULL, fencing_token=fencing_token+1,
        spent_ms=spent_ms+greatest(0,ceil(extract(epoch FROM clock_timestamp()-active_since)*1000)::int)
    WHERE jobs.run_id=sqlc.arg(run_id) AND jobs.status='running' AND lease_until>clock_timestamp()
    RETURNING jobs.run_id
), waiting AS (
    UPDATE agent_runs r SET status='waiting_approval' FROM paused j
    WHERE r.id=j.run_id AND r.status='running' RETURNING r.id
)
INSERT INTO pending_tool_actions(run_id,sequence,tool_name,version,arguments)
SELECT w.id,sqlc.arg(seq)::int,sqlc.arg(tool_name)::text,sqlc.arg(version)::int,sqlc.arg(arguments)::jsonb
FROM waiting w;
