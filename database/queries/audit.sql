-- name: AuditSecurity :exec
INSERT INTO audit_events(user_id,actor,event_type,metadata)
VALUES ($1,$2,$3,$4);

-- name: AuditRun :execrows
INSERT INTO audit_events(user_id,actor,event_type,run_id,metadata)
SELECT r.user_id,sqlc.arg(actor)::text,sqlc.arg(event_type)::text,r.id,sqlc.arg(metadata)::jsonb
FROM agent_runs r WHERE r.id=sqlc.arg(run_id);

-- name: ReadAudit :many
SELECT id,actor,event_type,run_id,metadata,created_at
FROM audit_events
WHERE user_id=$1 AND (sqlc.arg(before_id)::bigint=0 OR id<sqlc.arg(before_id))
AND (sqlc.narg(run_filter)::uuid IS NULL OR run_id=sqlc.narg(run_filter))
ORDER BY id DESC LIMIT 50;
