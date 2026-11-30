-- name: RegisterStudent :one
WITH new_user AS (
    INSERT INTO users (email,password_hash,role) VALUES ($1,$2,'student') RETURNING id
)
INSERT INTO teacher_sessions (user_id,token_hash,expires_at)
SELECT id,$3,$4 FROM new_user RETURNING user_id;

-- name: StudentByEmail :one
SELECT id,password_hash FROM users WHERE email=$1 AND role='student';

-- name: StudentForSession :one
SELECT ts.user_id FROM teacher_sessions ts JOIN users u ON u.id=ts.user_id
WHERE ts.token_hash=$1 AND ts.expires_at>now() AND u.role='student';

-- name: CreateStudentSession :exec
INSERT INTO teacher_sessions (user_id,token_hash,expires_at)
SELECT id,$2,$3 FROM users WHERE id=$1 AND role='student';

-- name: DeleteStudentSession :exec
DELETE FROM teacher_sessions ts USING users u WHERE ts.user_id=u.id AND u.role='student' AND ts.token_hash=$1;

-- name: DeleteStudentAccount :execrows
DELETE FROM users WHERE id=$1 AND role='student';

-- name: ListStudentResults :many
SELECT id,exam_title,quiz_title,exam_date,score,max_score,percent,status
FROM student_results WHERE user_id=$1 ORDER BY exam_date DESC,id DESC;

-- name: GetStudentResult :one
SELECT * FROM student_results WHERE user_id=$1 AND id=$2;

-- name: DeleteStudentResult :execrows
DELETE FROM student_results WHERE user_id=$1 AND id=$2;
