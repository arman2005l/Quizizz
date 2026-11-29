-- +goose Up
ALTER TABLE participants
    ALTER COLUMN started_at DROP NOT NULL,
    ALTER COLUMN deadline DROP NOT NULL,
    ADD COLUMN normalized_name text,
    ADD COLUMN normalized_student_id text;

UPDATE participants SET normalized_name = lower(btrim(first_name) || ' ' || btrim(last_name)),
    normalized_student_id = lower(btrim(student_id)) WHERE normalized_name IS NULL;

ALTER TABLE participants
    ALTER COLUMN normalized_name SET NOT NULL;

CREATE UNIQUE INDEX participants_normalized_name_idx ON participants (session_id, normalized_name);
CREATE UNIQUE INDEX participants_normalized_student_idx ON participants (session_id, normalized_student_id)
    WHERE normalized_student_id IS NOT NULL;

-- +goose Down
DROP INDEX participants_normalized_student_idx;
DROP INDEX participants_normalized_name_idx;
ALTER TABLE participants DROP COLUMN normalized_student_id, DROP COLUMN normalized_name,
    ALTER COLUMN started_at SET NOT NULL, ALTER COLUMN deadline SET NOT NULL;
