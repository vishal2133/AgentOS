-- +goose Up
CREATE TABLE jarvis_memory (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    turns jsonb NOT NULL CHECK (jsonb_typeof(turns) = 'array' AND jsonb_array_length(turns) BETWEEN 1 AND 3)
);
GRANT SELECT, INSERT, UPDATE, DELETE ON jarvis_memory TO agentos_api;

-- +goose Down
DROP TABLE jarvis_memory;
