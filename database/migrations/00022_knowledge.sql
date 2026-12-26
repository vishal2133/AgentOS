-- +goose Up
CREATE TABLE agent_knowledge (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 agent_id uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
 name text NOT NULL,
 chunks jsonb NOT NULL,
 UNIQUE(agent_id,name)
);
GRANT SELECT,INSERT,DELETE ON agent_knowledge TO agentos_api;
-- +goose Down
DROP TABLE agent_knowledge;
