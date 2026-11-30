-- +goose Up
ALTER TABLE sessions ADD COLUMN released_at timestamptz;
ALTER TABLE participants ADD COLUMN status text NOT NULL DEFAULT 'not_started'
    CHECK (status IN ('not_started','in_progress','submitted','did_not_start'));
ALTER TABLE participants ADD COLUMN max_score integer;
ALTER TABLE participants ADD COLUMN finalized_at timestamptz;
UPDATE participants SET status = CASE WHEN submitted_at IS NOT NULL THEN 'submitted' WHEN started_at IS NOT NULL THEN 'in_progress' ELSE 'not_started' END;

-- +goose Down
ALTER TABLE participants DROP COLUMN finalized_at, DROP COLUMN max_score, DROP COLUMN status;
ALTER TABLE sessions DROP COLUMN released_at;
