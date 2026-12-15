-- name: Bootstrap :execrows
INSERT INTO users(email,password_hash)
SELECT $1::text, $2::text WHERE NOT EXISTS (SELECT FROM users)
ON CONFLICT DO NOTHING;

-- name: Operator :one
SELECT id, password_hash FROM users WHERE email = $1;

-- name: StartSession :one
INSERT INTO operator_sessions(token_hash,user_id,expires_at)
VALUES ($1,$2,now()+interval '8 hours') RETURNING expires_at;

-- name: SessionOwner :one
SELECT user_id FROM operator_sessions WHERE token_hash=$1 AND expires_at > now();

-- name: EndSession :exec
DELETE FROM operator_sessions WHERE token_hash=$1;

-- name: PurgeExpired :exec
DELETE FROM operator_sessions WHERE expires_at <= now();

-- name: ActiveKey :one
SELECT user_id, scopes FROM api_keys WHERE key_hash=$1 AND revoked_at IS NULL;

-- name: IssueKey :one
INSERT INTO api_keys(user_id,key_hash,scopes,name) VALUES ($1,$2,$3,$4)
RETURNING id, name, scopes, created_at;

-- name: ListKeys :many
SELECT id, name, scopes, created_at, revoked_at FROM api_keys
WHERE user_id=$1 ORDER BY created_at DESC, id;

-- name: RevokeKey :execrows
UPDATE api_keys SET revoked_at=coalesce(revoked_at,now())
WHERE id=$1 AND user_id=$2;
