-- name: ListClasses :many
SELECT * FROM classes WHERE owner_id = $1 ORDER BY name, id;

-- name: CreateClass :one
INSERT INTO classes (owner_id, name, description) VALUES ($1, $2, $3) RETURNING *;

-- name: RenameClass :one
UPDATE classes SET name = $3 WHERE owner_id = $1 AND id = $2 RETURNING *;

-- name: DeleteClass :execrows
DELETE FROM classes WHERE owner_id = $1 AND id = $2;

-- name: MoveQuiz :execrows
UPDATE quizzes SET class_id = sqlc.narg(class_id)
WHERE quizzes.owner_id = sqlc.arg(owner_id) AND quizzes.id = sqlc.arg(quiz_id)
AND (sqlc.narg(class_id)::bigint IS NULL OR EXISTS (
    SELECT 1 FROM classes WHERE classes.owner_id = sqlc.arg(owner_id) AND classes.id = sqlc.narg(class_id)
));

-- name: ExamHistoryStats :many
SELECT s.id, count(p.id) AS participant_count,
    COALESCE(avg(100.0 * p.score / NULLIF(p.max_score, 0)), -1)::float8 AS average_percent
FROM sessions s LEFT JOIN participants p ON p.session_id = s.id
WHERE s.quiz_id = $1 GROUP BY s.id;
