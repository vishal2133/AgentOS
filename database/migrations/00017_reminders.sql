-- +goose Up
ALTER TABLE jarvis_tasks
 ADD COLUMN due_at timestamptz,
 ADD COLUMN notified_at timestamptz,
 ADD COLUMN event_id uuid,
 ADD COLUMN synced boolean NOT NULL DEFAULT false;
GRANT UPDATE(due_at, notified_at, event_id, synced) ON jarvis_tasks TO agentos_api;
CREATE INDEX jarvis_due ON jarvis_tasks(user_id,due_at) WHERE NOT completed AND notified_at IS NULL;

-- +goose Down
DROP INDEX jarvis_due;
ALTER TABLE jarvis_tasks DROP COLUMN due_at, DROP COLUMN notified_at, DROP COLUMN event_id, DROP COLUMN synced;
