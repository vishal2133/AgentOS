-- +goose Up
CREATE TABLE jarvis_calendar_state (
 user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 snapshot jsonb NOT NULL
);
GRANT SELECT,INSERT,UPDATE(snapshot) ON jarvis_calendar_state TO agentos_api;
ALTER TABLE jarvis_tasks ADD COLUMN calendar_checked_at timestamptz;
GRANT UPDATE(title,calendar_checked_at) ON jarvis_tasks TO agentos_api;

-- +goose Down
REVOKE UPDATE(title) ON jarvis_tasks FROM agentos_api;
ALTER TABLE jarvis_tasks DROP COLUMN calendar_checked_at;
DROP TABLE jarvis_calendar_state;
