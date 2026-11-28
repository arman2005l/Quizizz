-- +goose Up
ALTER TABLE sessions
    ADD COLUMN quiz_title text,
    ADD COLUMN entry_ends_at timestamptz,
    ADD COLUMN shuffle_questions boolean NOT NULL DEFAULT false,
    ADD COLUMN shuffle_choices boolean NOT NULL DEFAULT false,
    ADD COLUMN allow_backtracking boolean NOT NULL DEFAULT true,
    ADD COLUMN require_student_id boolean NOT NULL DEFAULT false,
    ADD COLUMN require_access_key boolean NOT NULL DEFAULT false,
    ADD COLUMN expires_at timestamptz,
    ADD COLUMN results_released_at timestamptz;

UPDATE sessions AS s SET
    quiz_title = q.title,
    entry_ends_at = s.starts_at + s.entry_window_sec * interval '1 second',
    shuffle_questions = q.shuffle_questions,
    shuffle_choices = q.shuffle_choices,
    allow_backtracking = q.allow_backtracking,
    require_student_id = q.require_student_id,
    require_access_key = q.require_access_key,
    expires_at = q.expires_at
FROM quizzes AS q WHERE q.id = s.quiz_id;

ALTER TABLE sessions
    ALTER COLUMN quiz_title SET NOT NULL,
    ALTER COLUMN entry_ends_at SET NOT NULL,
    ADD CONSTRAINT sessions_entry_ends_check CHECK (entry_ends_at >= starts_at
        AND entry_ends_at <= starts_at + entry_window_sec * interval '1 second');

-- +goose Down
ALTER TABLE sessions
    DROP CONSTRAINT sessions_entry_ends_check,
    DROP COLUMN quiz_title,
    DROP COLUMN entry_ends_at,
    DROP COLUMN shuffle_questions,
    DROP COLUMN shuffle_choices,
    DROP COLUMN allow_backtracking,
    DROP COLUMN require_student_id,
    DROP COLUMN require_access_key,
    DROP COLUMN expires_at,
    DROP COLUMN results_released_at;
