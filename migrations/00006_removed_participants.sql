-- +goose Up
CREATE TABLE removed_participants (
    session_id bigint NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL CHECK (octet_length(token_hash) = 32),
    PRIMARY KEY (session_id, token_hash)
);

-- +goose Down
DROP TABLE removed_participants;
