-- name: ToolCatalog :many
SELECT * FROM tools ORDER BY name;

-- name: SetToolEnabled :execrows
UPDATE tools SET enabled=$1 WHERE name=$2;

-- name: LockPolicyOwner :one
SELECT id FROM agents WHERE id=$1 AND user_id=$2 AND archived_at IS NULL FOR UPDATE;

-- name: ClearPolicy :exec
DELETE FROM agent_tool_policies WHERE agent_id=$1;

-- name: AllowTool :execrows
INSERT INTO agent_tool_policies(agent_id,tool_name,version,require_approval)
SELECT sqlc.arg(agent_id)::uuid,t.name,t.version,sqlc.arg(gate)::bool FROM tools t
WHERE t.name=sqlc.arg(name) AND t.enabled AND t.version=sqlc.arg(expected_version);

-- name: SnapshotGrants :exec
INSERT INTO run_tool_grants(run_id,tool_name,version,require_approval)
SELECT r.id,t.name,t.version,p.require_approval FROM agent_runs r
JOIN agent_tool_policies p ON p.agent_id=r.agent_id
JOIN tools t ON t.name=p.tool_name AND t.version=p.version
WHERE r.id=$1 AND t.enabled AND (r.agent_snapshot->'limits'->>'max_tool_calls')::int > 0;

-- name: OfferedTools :many
SELECT t.* FROM tools t
JOIN run_tool_grants g ON g.tool_name=t.name AND g.version=t.version
JOIN agent_runs r ON r.id=g.run_id
JOIN agents a ON a.id=r.agent_id AND a.archived_at IS NULL
JOIN agent_tool_policies p ON p.agent_id=a.id AND p.tool_name=t.name AND p.version=t.version
WHERE g.run_id=$1 AND t.enabled
AND ((r.input->>'workflow'='incident' AND t.name IN
    ('get_container_status','get_application_logs','get_resource_metrics','check_service_health',
     'check_dependency_health','restart_test_container'))
    OR (r.input->>'workflow' IS NULL AND t.name='check_health'))
ORDER BY t.name
FOR SHARE OF a,t;

-- name: LockToolClaim :one
SELECT j.run_id, (r.agent_snapshot->'limits'->>'max_tool_calls')::int AS budget,
 coalesce(r.input->>'instance','')::text AS instance,
 coalesce(r.input->>'fallback','')::text AS fallback,
 (r.agent_snapshot->'limits'->>'max_iterations')::int AS iterations,
 (r.agent_snapshot->'limits'->>'max_retries')::int AS retries,
 (r.agent_snapshot->'limits'->>'token_budget')::int AS tokens
FROM jobs j JOIN agent_runs r ON r.id=j.run_id
JOIN agents a ON a.id=r.agent_id AND a.archived_at IS NULL
WHERE j.id=$1 AND j.worker_id=$2 AND j.fencing_token=$3 AND j.status='running'
AND r.status='running' AND j.lease_until > clock_timestamp()
AND coalesce(j.active_since,r.started_at) + (r.agent_snapshot->'limits'->>'timeout_seconds')::int * interval '1 second'
    > clock_timestamp() + j.spent_ms * interval '1 millisecond'
FOR UPDATE OF j,r FOR SHARE OF a;

-- name: RecordToolCall :exec
INSERT INTO tool_calls(run_id,tool_name,version,arguments,result) VALUES ($1,$2,$3,$4,$5);

-- name: ProbeDatabase :one
SELECT 1::int AS probe;
