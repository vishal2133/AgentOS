-- +goose Up
CREATE TABLE audit_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 user_id uuid NOT NULL REFERENCES users(id),
 actor text NOT NULL CHECK(actor IN ('operator','api_key','worker','system')),
 run_id uuid REFERENCES agent_runs(id),
 event_type text NOT NULL CHECK(length(event_type) BETWEEN 1 AND 64),
 metadata jsonb NOT NULL CHECK(jsonb_typeof(metadata)='object'),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX audit_owner ON audit_events(user_id,id DESC);
CREATE INDEX audit_run ON audit_events(run_id,id DESC) WHERE run_id IS NOT NULL;
GRANT SELECT,INSERT ON audit_events TO agentos_api;

-- +goose Down
DROP TABLE audit_events;
