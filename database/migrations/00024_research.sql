-- +goose Up
CREATE TABLE research_searches (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 agent_id uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 results jsonb
);
CREATE INDEX research_recent ON research_searches(agent_id,created_at);
GRANT SELECT,INSERT,UPDATE(results),DELETE ON research_searches TO agentos_api;
-- +goose Down
DROP TABLE research_searches;
