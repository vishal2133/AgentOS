-- +goose Up
CREATE TABLE review_workflows (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 lead uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
 author uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
 reviewer uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
 name text NOT NULL CHECK(length(name) BETWEEN 1 AND 80),
 CHECK(lead<>author AND author<>reviewer AND reviewer<>lead),
 UNIQUE(lead,name)
);
GRANT SELECT,INSERT,DELETE ON review_workflows TO agentos_api;
-- +goose Down
DROP TABLE review_workflows;
