-- name: CreateQuiz :one
INSERT INTO quizzes (owner_id, temp_owner_id, expires_at, title, entry_window_sec, duration_sec,
    shuffle_questions, shuffle_choices, allow_backtracking, require_student_id)
SELECT sqlc.narg(owner_id)::bigint, sqlc.narg(temp_owner_id)::bigint, t.expires_at, sqlc.arg(title),
    sqlc.arg(entry_window_sec), sqlc.arg(duration_sec), sqlc.arg(shuffle_questions),
    sqlc.arg(shuffle_choices), sqlc.arg(allow_backtracking), sqlc.arg(require_student_id)
FROM (SELECT 1) AS seed LEFT JOIN temp_owners AS t
    ON t.id = sqlc.narg(temp_owner_id) AND t.expires_at > now()
WHERE sqlc.narg(temp_owner_id)::bigint IS NULL OR t.id IS NOT NULL
RETURNING quizzes.*;

-- name: ListOwnedQuizzes :many
SELECT * FROM quizzes WHERE (owner_id = sqlc.narg(owner_id) OR temp_owner_id = sqlc.narg(temp_owner_id))
    AND (expires_at IS NULL OR expires_at > now()) ORDER BY id DESC;

-- name: LockOwnedQuiz :one
SELECT * FROM quizzes WHERE id = sqlc.arg(id)
    AND (owner_id = sqlc.narg(owner_id) OR temp_owner_id = sqlc.narg(temp_owner_id))
    AND (expires_at IS NULL OR expires_at > now()) FOR UPDATE;

-- name: ReadOwnedQuiz :one
SELECT * FROM quizzes WHERE id = sqlc.arg(id)
    AND (owner_id = sqlc.narg(owner_id) OR temp_owner_id = sqlc.narg(temp_owner_id))
    AND (expires_at IS NULL OR expires_at > now()) FOR SHARE;

-- name: UpdateQuiz :one
UPDATE quizzes SET title = $2, entry_window_sec = $3, duration_sec = $4, shuffle_questions = $5,
    shuffle_choices = $6, allow_backtracking = $7, require_student_id = $8 WHERE id = $1 RETURNING *;

-- name: DeleteQuiz :exec
DELETE FROM quizzes WHERE id = $1;

-- name: QuizHasExams :one
SELECT EXISTS (SELECT 1 FROM sessions WHERE quiz_id = $1);

-- name: DuplicateQuiz :one
INSERT INTO quizzes (owner_id, temp_owner_id, expires_at, title, entry_window_sec, duration_sec,
    shuffle_questions, shuffle_choices, allow_backtracking, require_student_id, require_access_key)
SELECT owner_id, temp_owner_id, expires_at, title, entry_window_sec, duration_sec,
    shuffle_questions, shuffle_choices, allow_backtracking, require_student_id, require_access_key
FROM quizzes AS source WHERE source.id = $1 RETURNING quizzes.*;

-- name: DuplicateQuestions :exec
INSERT INTO questions (quiz_id, position, kind, prompt, options, correct, points)
SELECT sqlc.arg(new_quiz_id)::bigint, position, kind, prompt, options, correct, points
FROM questions AS source WHERE source.quiz_id = sqlc.arg(source_quiz_id);

-- name: ListQuestions :many
SELECT * FROM questions WHERE quiz_id = $1 ORDER BY position;

-- name: CreateQuestion :one
INSERT INTO questions (quiz_id, position, kind, prompt, options, correct, points)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING *;

-- name: UpdateQuestion :one
UPDATE questions SET kind = $3, prompt = $4, options = $5, correct = $6, points = $7
WHERE quiz_id = $1 AND id = $2 RETURNING *;

-- name: DeleteQuestion :execrows
DELETE FROM questions WHERE quiz_id = $1 AND id = $2;

-- name: ReorderQuestions :exec
UPDATE questions AS q SET position = (ordered.ordinality - 1)::integer
FROM unnest(sqlc.arg(question_ids)::bigint[]) WITH ORDINALITY AS ordered(id, ordinality)
WHERE q.quiz_id = sqlc.arg(quiz_id) AND q.id = ordered.id;

-- name: CreateExam :one
INSERT INTO sessions (quiz_id, join_code, quiz_title, entry_window_sec, duration_sec, starts_at, entry_ends_at,
    shuffle_questions, shuffle_choices, allow_backtracking, require_student_id, require_access_key, expires_at, status)
SELECT id, sqlc.arg(join_code), title, entry_window_sec, duration_sec, sqlc.arg(starts_at)::timestamptz,
    sqlc.arg(starts_at)::timestamptz + entry_window_sec * interval '1 second',
    shuffle_questions, shuffle_choices, allow_backtracking, require_student_id, require_access_key, expires_at, 'open'
FROM quizzes AS source WHERE source.id = sqlc.arg(quiz_id)
ON CONFLICT (join_code) DO NOTHING RETURNING sessions.*;

-- name: ListExams :many
SELECT * FROM sessions WHERE quiz_id = $1 ORDER BY starts_at DESC, id DESC;

-- name: GetExam :one
SELECT * FROM sessions WHERE quiz_id = $1 AND id = $2;

-- name: CloseExam :one
UPDATE sessions SET entry_ends_at = least(entry_ends_at, greatest(starts_at, sqlc.arg(closed_at)::timestamptz)),
    status = 'closed' WHERE quiz_id = $1 AND id = $2 RETURNING *;

-- name: ResolveExam :one
SELECT quiz_title, starts_at, entry_ends_at, expires_at FROM sessions WHERE join_code = $1;
