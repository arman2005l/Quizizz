-- +goose Up
ALTER TABLE quizzes ADD COLUMN description text;
ALTER TABLE sessions ADD COLUMN description text;
-- +goose Down
ALTER TABLE sessions DROP COLUMN description;
ALTER TABLE quizzes DROP COLUMN description;
