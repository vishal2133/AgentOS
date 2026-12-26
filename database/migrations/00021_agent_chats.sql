-- +goose Up
-- The run owns the prompt, result, agent and user. Only link messages and buffer live text here.
CREATE TABLE chat_turns (
    run_id uuid PRIMARY KEY REFERENCES agent_runs(id) ON DELETE CASCADE,
    thread_id uuid NOT NULL,
    position bigint GENERATED ALWAYS AS IDENTITY,
    draft text NOT NULL DEFAULT '' CHECK (length(draft)<=3000),
    fence bigint NOT NULL DEFAULT 0
);
CREATE INDEX chat_turns_history ON chat_turns(thread_id, position DESC);
GRANT SELECT, INSERT(run_id, thread_id), UPDATE(draft, fence) ON chat_turns TO agentos_api;

-- +goose Down
DROP TABLE chat_turns;
