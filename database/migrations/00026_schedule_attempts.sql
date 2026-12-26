-- +goose Up
ALTER TABLE agent_schedules ADD COLUMN dispatch_attempts int NOT NULL DEFAULT 0 CHECK(dispatch_attempts BETWEEN 0 AND 3);
-- +goose Down
ALTER TABLE agent_schedules DROP COLUMN dispatch_attempts;
