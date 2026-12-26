-- +goose Up
CREATE TABLE agent_schedules(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 agent_id uuid NOT NULL REFERENCES agents(id),
 kind text NOT NULL CHECK(kind IN ('news','jobs','interview','learning')),
 topic text NOT NULL CHECK(length(topic) BETWEEN 1 AND 160),
 zone text NOT NULL, clock_time text NOT NULL, weekday int NOT NULL CHECK(weekday BETWEEN -1 AND 6),
 next_at timestamptz NOT NULL, paused boolean NOT NULL DEFAULT false,
 requested boolean NOT NULL DEFAULT false,
 lease uuid, lease_until timestamptz, last_attempt timestamptz,
 last_issue text, removed boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agent_schedule_due ON agent_schedules(next_at) WHERE NOT removed AND NOT paused;
CREATE TABLE schedule_reports(
 run_id uuid PRIMARY KEY REFERENCES agent_runs(id),
 schedule_id uuid NOT NULL REFERENCES agent_schedules(id),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX schedule_history ON schedule_reports(schedule_id,created_at DESC);
GRANT SELECT,INSERT,UPDATE ON agent_schedules TO agentos_api;
GRANT SELECT,INSERT ON schedule_reports TO agentos_api;
-- +goose Down
DROP TABLE schedule_reports;
DROP TABLE agent_schedules;
