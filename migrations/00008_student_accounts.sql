-- +goose Up
ALTER TABLE users ADD COLUMN role text NOT NULL DEFAULT 'teacher' CHECK (role IN ('teacher','student'));
ALTER TABLE participants ADD COLUMN user_id bigint REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN account_linked boolean NOT NULL DEFAULT false,
    ADD COLUMN snapshot_saved boolean NOT NULL DEFAULT false;
CREATE INDEX participants_user_idx ON participants(user_id) WHERE user_id IS NOT NULL;
CREATE TABLE student_results (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source_participant_id bigint NOT NULL UNIQUE,
    exam_title text NOT NULL,
    quiz_title text NOT NULL,
    exam_date timestamptz NOT NULL,
    score bigint NOT NULL,
    max_score bigint NOT NULL,
    percent double precision NOT NULL,
    status text NOT NULL,
    questions jsonb NOT NULL
);
CREATE INDEX student_results_user_date_idx ON student_results(user_id, exam_date DESC, id DESC);

-- +goose Down
DROP TABLE student_results;
ALTER TABLE participants DROP COLUMN snapshot_saved, DROP COLUMN account_linked, DROP COLUMN user_id;
DELETE FROM users WHERE role='student';
ALTER TABLE users DROP COLUMN role;
