-- +goose Up
ALTER TABLE jarvis_tasks
 ADD COLUMN recurrence text NOT NULL DEFAULT '' CHECK (recurrence IN ('','daily','weekdays','weekly')),
 ADD COLUMN snoozed_until timestamptz;
GRANT UPDATE(snoozed_until) ON jarvis_tasks TO agentos_api;
CREATE TABLE jarvis_alerts (
 user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 alert_key text NOT NULL,
 valid_until timestamptz NOT NULL,
 PRIMARY KEY(user_id,alert_key)
);
GRANT SELECT, INSERT, DELETE ON jarvis_alerts TO agentos_api;

-- +goose Down
DROP TABLE jarvis_alerts;
ALTER TABLE jarvis_tasks DROP COLUMN recurrence, DROP COLUMN snoozed_until;
