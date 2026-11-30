-- name: RegisterTeacher :one
WITH new_user AS (
    INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id
)
INSERT INTO teacher_sessions (user_id, token_hash, expires_at)
SELECT id, $3, $4 FROM new_user
RETURNING user_id;

-- name: TeacherByEmail :one
SELECT id, password_hash FROM users WHERE email = $1 AND role = 'teacher';

-- name: CreateTeacherSession :exec
INSERT INTO teacher_sessions (user_id, token_hash, expires_at)
SELECT id, $2, $3 FROM users WHERE id = $1 AND role = 'teacher';

-- name: TeacherForSession :one
SELECT ts.user_id FROM teacher_sessions ts JOIN users u ON u.id=ts.user_id
WHERE ts.token_hash = $1 AND ts.expires_at > now() AND u.role='teacher';

-- name: DeleteTeacherSession :exec
DELETE FROM teacher_sessions WHERE token_hash = $1;

-- name: CreateTempOwner :one
INSERT INTO temp_owners (token_hash, expires_at) VALUES ($1, $2) RETURNING id;

-- name: TempOwnerForToken :one
SELECT id FROM temp_owners WHERE token_hash = $1 AND expires_at > now();

-- name: DeleteTempOwner :exec
DELETE FROM temp_owners WHERE token_hash = $1;

-- name: DeleteExpiredTeacherSessions :exec
DELETE FROM teacher_sessions WHERE expires_at <= now();

-- name: DeleteExpiredQuizzes :exec
DELETE FROM quizzes WHERE expires_at <= now();

-- name: DeleteExpiredTempOwners :exec
DELETE FROM temp_owners WHERE expires_at <= now()
    AND NOT EXISTS (SELECT 1 FROM quizzes WHERE quizzes.temp_owner_id = temp_owners.id);
