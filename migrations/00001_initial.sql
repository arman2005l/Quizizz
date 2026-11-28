-- +goose Up
CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text NOT NULL UNIQUE CHECK (email = lower(email) AND length(email) BETWEEN 1 AND 254),
    password_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE teacher_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX teacher_sessions_user_idx ON teacher_sessions (user_id);
CREATE INDEX teacher_sessions_expiry_idx ON teacher_sessions (expires_at);

CREATE TABLE temp_owners (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL
);
CREATE INDEX temp_owners_expiry_idx ON temp_owners (expires_at);

CREATE TABLE classes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (owner_id, id)
);

CREATE TABLE quizzes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id bigint REFERENCES users(id) ON DELETE CASCADE,
    temp_owner_id bigint REFERENCES temp_owners(id) ON DELETE CASCADE,
    class_id bigint,
    title text NOT NULL CHECK (btrim(title) <> ''),
    entry_window_sec integer NOT NULL DEFAULT 900 CHECK (entry_window_sec > 0),
    duration_sec integer NOT NULL DEFAULT 300 CHECK (duration_sec > 0),
    shuffle_questions boolean NOT NULL DEFAULT false,
    shuffle_choices boolean NOT NULL DEFAULT false,
    allow_backtracking boolean NOT NULL DEFAULT true,
    require_student_id boolean NOT NULL DEFAULT false,
    require_access_key boolean NOT NULL DEFAULT false,
    expires_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (owner_id, class_id) REFERENCES classes(owner_id, id) ON DELETE SET NULL (class_id),
    CHECK ((owner_id IS NOT NULL AND temp_owner_id IS NULL AND expires_at IS NULL)
        OR (owner_id IS NULL AND temp_owner_id IS NOT NULL AND class_id IS NULL AND expires_at IS NOT NULL))
);
CREATE INDEX quizzes_owner_class_idx ON quizzes (owner_id, class_id);
CREATE INDEX quizzes_temp_owner_idx ON quizzes (temp_owner_id) WHERE temp_owner_id IS NOT NULL;
CREATE INDEX quizzes_expiry_idx ON quizzes (expires_at) WHERE expires_at IS NOT NULL;

CREATE TABLE questions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    quiz_id bigint NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    position integer NOT NULL CHECK (position >= 0),
    kind text NOT NULL CHECK (btrim(kind) <> ''),
    prompt text NOT NULL CHECK (btrim(prompt) <> ''),
    options jsonb NOT NULL,
    correct jsonb NOT NULL,
    points integer NOT NULL DEFAULT 1 CHECK (points >= 0),
    UNIQUE (quiz_id, position) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE TABLE sessions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    quiz_id bigint NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    join_code text NOT NULL UNIQUE CHECK (join_code ~ '^[23456789ABCDEFGHJKLMNPQRSTUVWXYZ]{6}$'),
    entry_window_sec integer NOT NULL CHECK (entry_window_sec > 0),
    duration_sec integer NOT NULL CHECK (duration_sec > 0),
    starts_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'open', 'closed', 'cancelled')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_quiz_starts_idx ON sessions (quiz_id, starts_at DESC);

CREATE TABLE participants (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    session_id bigint NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    first_name text NOT NULL CHECK (btrim(first_name) <> ''),
    last_name text NOT NULL CHECK (btrim(last_name) <> ''),
    student_id text CHECK (btrim(student_id) <> ''),
    access_key_hash bytea CHECK (octet_length(access_key_hash) = 32),
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    shuffle_seed bigint NOT NULL,
    started_at timestamptz NOT NULL,
    deadline timestamptz NOT NULL CHECK (deadline > started_at),
    submitted_at timestamptz CHECK (submitted_at >= started_at),
    score bigint CHECK (score >= 0)
);
CREATE INDEX participants_session_idx ON participants (session_id);
CREATE UNIQUE INDEX participants_student_idx ON participants (session_id, student_id) WHERE student_id IS NOT NULL;
CREATE UNIQUE INDEX participants_access_key_idx ON participants (session_id, access_key_hash) WHERE access_key_hash IS NOT NULL;
CREATE UNIQUE INDEX participants_name_idx ON participants (session_id, lower(btrim(first_name)), lower(btrim(last_name)));

CREATE TABLE answers (
    participant_id bigint NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    question_id bigint NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    response jsonb NOT NULL,
    is_correct boolean NOT NULL,
    answered_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (participant_id, question_id)
);
CREATE INDEX answers_question_idx ON answers (question_id);

-- +goose Down
DROP TABLE answers;
DROP TABLE participants;
DROP TABLE sessions;
DROP TABLE questions;
DROP TABLE quizzes;
DROP TABLE classes;
DROP TABLE temp_owners;
DROP TABLE teacher_sessions;
DROP TABLE users;
