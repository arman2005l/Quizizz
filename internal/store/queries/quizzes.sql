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

-- name: StudentExam :one
SELECT p.*, s.quiz_id, s.quiz_title, s.entry_ends_at, s.duration_sec, s.shuffle_questions, s.shuffle_choices,
    s.allow_backtracking, s.require_student_id, s.results_released_at, s.starts_at
FROM participants p JOIN sessions s ON s.id = p.session_id WHERE p.token_hash = $1 AND s.join_code = $2;

-- name: JoinParticipant :one
INSERT INTO participants (session_id, first_name, last_name, student_id, normalized_name, normalized_student_id, token_hash, shuffle_seed)
SELECT id, $2, $3, NULLIF($4, ''), $5, NULLIF($6, ''), $7, $8
FROM sessions WHERE join_code = $1 AND starts_at <= $9::timestamptz AND entry_ends_at > $9::timestamptz
RETURNING *;

-- name: StartParticipant :one
UPDATE participants SET started_at = COALESCE(started_at, $2::timestamptz), deadline = COALESCE(deadline, $2::timestamptz + s.duration_sec * interval '1 second')
FROM sessions s WHERE participants.id = $1 AND participants.session_id = s.id RETURNING participants.*;

-- name: QuestionsForParticipant :many
SELECT q.* FROM questions q JOIN participants p ON p.session_id = (SELECT session_id FROM participants WHERE participants.id = $1)
WHERE q.quiz_id = (SELECT quiz_id FROM sessions WHERE sessions.id = p.session_id) ORDER BY q.position;

-- name: UpsertAnswer :exec
INSERT INTO answers (participant_id, question_id, response, is_correct, answered_at) VALUES ($1, $2, $3, false, $4)
ON CONFLICT (participant_id, question_id) DO UPDATE SET response = EXCLUDED.response, answered_at = EXCLUDED.answered_at;

-- name: SubmitParticipant :one
UPDATE participants SET submitted_at = COALESCE(submitted_at, COALESCE(deadline, $2::timestamptz))
WHERE id = $1 RETURNING *;

-- name: AutoFinalizeParticipant :one
UPDATE participants SET submitted_at = deadline WHERE id = $1 AND submitted_at IS NULL AND deadline IS NOT NULL AND deadline + $2 * interval '1 second' < $3::timestamptz RETURNING *;

-- name: CountParticipants :one
SELECT count(*)::bigint FROM participants WHERE session_id = $1;
