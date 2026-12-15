-- name: CreateAgent :one
INSERT INTO agents (user_id, name, instructions, provider, model, max_iterations,
    max_tool_calls, timeout_seconds, token_budget, max_retries)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
ON CONFLICT (user_id, lower(name)) WHERE archived_at IS NULL DO NOTHING
RETURNING *;

-- name: ListAgents :many
SELECT * FROM agents WHERE user_id=$1 AND archived_at IS NULL
ORDER BY created_at DESC, id LIMIT $2 OFFSET $3;

-- name: GetAgent :one
SELECT * FROM agents WHERE id=$1 AND user_id=$2 AND archived_at IS NULL;

-- name: UpdateAgent :one
UPDATE agents SET
    name=coalesce(sqlc.narg(name),name),
    instructions=coalesce(sqlc.narg(instructions),instructions),
    provider=coalesce(sqlc.narg(provider),provider),
    model=coalesce(sqlc.narg(model),model),
    max_iterations=coalesce(sqlc.narg(max_iterations),max_iterations),
    max_tool_calls=coalesce(sqlc.narg(max_tool_calls),max_tool_calls),
    timeout_seconds=coalesce(sqlc.narg(timeout_seconds),timeout_seconds),
    token_budget=coalesce(sqlc.narg(token_budget),token_budget),
    max_retries=coalesce(sqlc.narg(max_retries),max_retries),
    updated_at=statement_timestamp()
WHERE id=sqlc.arg(id) AND user_id=sqlc.arg(user_id) AND archived_at IS NULL
RETURNING *;

-- name: ArchiveAgent :execrows
UPDATE agents SET archived_at=statement_timestamp(), updated_at=statement_timestamp()
WHERE id=$1 AND user_id=$2 AND archived_at IS NULL;
