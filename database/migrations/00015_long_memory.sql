-- +goose Up
ALTER TABLE jarvis_memory DROP CONSTRAINT jarvis_memory_turns_check,
 ADD CONSTRAINT jarvis_memory_turns_check CHECK (jsonb_typeof(turns)='array' AND jsonb_array_length(turns) BETWEEN 1 AND 100),
 ADD COLUMN profile jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(profile)='array' AND jsonb_array_length(profile)<=16);

-- +goose Down
UPDATE jarvis_memory SET turns=jsonb_build_array(turns->-3,turns->-2,turns->-1) WHERE jsonb_array_length(turns)>3;
ALTER TABLE jarvis_memory DROP COLUMN profile, DROP CONSTRAINT jarvis_memory_turns_check,
 ADD CONSTRAINT jarvis_memory_turns_check CHECK (jsonb_typeof(turns)='array' AND jsonb_array_length(turns) BETWEEN 1 AND 3);
