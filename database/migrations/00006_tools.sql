-- +goose Up
CREATE TABLE tools (
    name text PRIMARY KEY,
    version integer NOT NULL CHECK (version > 0),
    description text NOT NULL,
    input_schema jsonb NOT NULL,
    enabled boolean NOT NULL DEFAULT false
);
INSERT INTO tools(name,version,description,input_schema,enabled) VALUES
('check_health',1,'Check AgentOS database connectivity. Use service agentos-db.',
 '{"type":"object","properties":{"service":{"type":"string","enum":["agentos-db"]}},"required":["service"],"additionalProperties":false}',true);

CREATE TABLE agent_tool_policies (
    agent_id uuid REFERENCES agents(id),
    tool_name text REFERENCES tools(name),
    version integer NOT NULL,
    PRIMARY KEY(agent_id, tool_name)
);
CREATE TABLE run_tool_grants (
    run_id uuid REFERENCES agent_runs(id),
    tool_name text REFERENCES tools(name),
    version integer NOT NULL,
    PRIMARY KEY(run_id, tool_name)
);
CREATE TABLE tool_calls (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id uuid NOT NULL REFERENCES agent_runs(id),
    tool_name text NOT NULL REFERENCES tools(name),
    version integer NOT NULL,
    arguments jsonb NOT NULL,
    result jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX tool_calls_run ON tool_calls(run_id);
GRANT SELECT, UPDATE(enabled) ON tools TO agentos_api;
GRANT SELECT, INSERT, DELETE ON agent_tool_policies TO agentos_api;
GRANT SELECT, INSERT ON run_tool_grants, tool_calls TO agentos_api;

-- +goose Down
DROP TABLE tool_calls, run_tool_grants, agent_tool_policies, tools;
