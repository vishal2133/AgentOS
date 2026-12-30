-- +goose Up
CREATE TABLE jarvis_expenses (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 paise bigint NOT NULL CHECK (paise BETWEEN 1 AND 999999999),
 label text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 70),
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX jarvis_expenses_by_user ON jarvis_expenses(user_id,recorded_at DESC);

GRANT SELECT, INSERT ON jarvis_expenses TO agentos_api;
-- +goose Down
DROP TABLE jarvis_expenses;
