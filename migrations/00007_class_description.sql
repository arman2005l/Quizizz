-- +goose Up
ALTER TABLE classes ADD COLUMN description text;

-- +goose Down
ALTER TABLE classes DROP COLUMN description;
