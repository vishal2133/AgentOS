-- +goose Up
ALTER TABLE agent_tool_policies ADD COLUMN require_approval boolean NOT NULL DEFAULT false;
ALTER TABLE run_tool_grants ADD COLUMN require_approval boolean NOT NULL DEFAULT false;

-- Bind the paused operation to the exact next result slot, including repeated
-- calls with identical arguments. Only a future approval workflow can resolve it.
CREATE TABLE pending_tool_actions (
    run_id uuid PRIMARY KEY REFERENCES agent_runs(id),
    sequence integer NOT NULL CHECK (sequence BETWEEN 1 AND 64),
    tool_name text NOT NULL REFERENCES tools(name),
    version integer NOT NULL CHECK (version>0),
    arguments jsonb NOT NULL CHECK (jsonb_typeof(arguments)='object'),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
GRANT SELECT, INSERT ON pending_tool_actions TO agentos_api;
ALTER TABLE run_events DROP CONSTRAINT run_events_kind_check;
ALTER TABLE run_events ADD CONSTRAINT run_events_kind_check CHECK (kind IN
    ('queued','running','retry_wait','completed','failed','waiting_approval',
     'model_started','revision','retry','tools','tool_result','final'));

-- +goose Down
-- Fail rather than silently weakening a policy or discarding a pending request.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS(SELECT FROM pending_tool_actions)
        OR EXISTS(SELECT FROM agent_tool_policies WHERE require_approval)
        OR EXISTS(SELECT FROM run_tool_grants WHERE require_approval) THEN
        RAISE EXCEPTION 'Approval policies or pending actions still exist';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE run_events DROP CONSTRAINT run_events_kind_check;
ALTER TABLE run_events ADD CONSTRAINT run_events_kind_check CHECK (kind IN
    ('queued','running','retry_wait','completed','failed',
     'model_started','revision','retry','tools','tool_result','final'));
DROP TABLE pending_tool_actions;
ALTER TABLE run_tool_grants DROP COLUMN require_approval;
ALTER TABLE agent_tool_policies DROP COLUMN require_approval;
