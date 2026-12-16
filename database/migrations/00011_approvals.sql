-- +goose Up
ALTER TABLE pending_tool_actions
    DROP CONSTRAINT pending_tool_actions_pkey,
    ADD COLUMN id uuid NOT NULL DEFAULT gen_random_uuid() PRIMARY KEY,
    ADD COLUMN status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','denied','expired','consumed')),
    ADD COLUMN expires_at timestamptz,
    ADD COLUMN decided_by uuid REFERENCES users(id),
    ADD COLUMN decided_at timestamptz,
    ADD COLUMN consumed_at timestamptz,
    ADD COLUMN expired_at timestamptz,
    ADD UNIQUE (run_id,sequence);
UPDATE pending_tool_actions SET expires_at=created_at+interval '15 minutes';
ALTER TABLE pending_tool_actions ALTER COLUMN expires_at SET NOT NULL,
    ALTER COLUMN expires_at SET DEFAULT (clock_timestamp()+interval '15 minutes');
CREATE UNIQUE INDEX one_open_action ON pending_tool_actions(run_id) WHERE status IN ('pending','approved');
CREATE INDEX approval_expiry ON pending_tool_actions(expires_at) WHERE status IN ('pending','approved');
GRANT UPDATE(status,decided_by,decided_at,consumed_at,expired_at) ON pending_tool_actions TO agentos_api;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT FROM pending_tool_actions WHERE status <> 'pending') THEN
        RAISE EXCEPTION 'Cannot discard approval history';
    END IF;
END $$;
-- +goose StatementEnd
DROP INDEX one_open_action;
DROP INDEX approval_expiry;
ALTER TABLE pending_tool_actions DROP COLUMN id, DROP COLUMN status,
    DROP COLUMN expires_at, DROP COLUMN decided_by, DROP COLUMN decided_at,
    DROP COLUMN consumed_at, DROP COLUMN expired_at,
    DROP CONSTRAINT pending_tool_actions_run_id_sequence_key, ADD PRIMARY KEY(run_id);
