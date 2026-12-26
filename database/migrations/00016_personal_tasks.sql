-- +goose Up
CREATE TABLE jarvis_tasks (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    number bigint NOT NULL CHECK (number > 0),
    title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 140),
    completed boolean NOT NULL DEFAULT false,
    PRIMARY KEY(user_id, number)
);
GRANT SELECT, INSERT, UPDATE(completed) ON jarvis_tasks TO agentos_api;

-- +goose Down
DROP TABLE jarvis_tasks;
