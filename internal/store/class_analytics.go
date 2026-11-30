package store

import (
	"context"

	"github.com/jackc/pgx/v5"
	"quickquiz/internal/service"
)

func (store *Quizzes) ClassAnalytics(ctx context.Context, ownerID, classID int64) (Class, service.ClassAnalytics, error) {
	var class Class
	var result service.ClassAnalytics
	err := pgx.BeginTxFunc(ctx, store.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id,name,COALESCE(description,''),created_at FROM classes WHERE id=$1 AND owner_id=$2`, classID, ownerID).Scan(&class.ID, &class.Name, &class.Description, &class.CreatedAt); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT s.id,s.quiz_id,s.quiz_title,s.starts_at FROM sessions s JOIN quizzes q ON q.id=s.quiz_id WHERE q.class_id=$1 AND q.owner_id=$2 ORDER BY s.starts_at,s.id`, classID, ownerID)
		if err != nil {
			return err
		}
		exams, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (service.ClassExam, error) {
			var exam service.ClassExam
			err := row.Scan(&exam.ID, &exam.QuizID, &exam.QuizTitle, &exam.Date)
			return exam, err
		})
		if err != nil {
			return err
		}
		examIndex := map[int64]int{}
		for index, exam := range exams {
			examIndex[exam.ID] = index
		}
		rows, err = tx.Query(ctx, `SELECT qu.quiz_id,qu.id,qu.prompt FROM questions qu JOIN quizzes q ON q.id=qu.quiz_id WHERE q.class_id=$1 AND q.owner_id=$2 ORDER BY qu.quiz_id,qu.position,qu.id`, classID, ownerID)
		if err != nil {
			return err
		}
		questions := map[int64][]service.AnalyticsQuestion{}
		for rows.Next() {
			var quizID int64
			var question service.AnalyticsQuestion
			if err := rows.Scan(&quizID, &question.ID, &question.Text); err != nil {
				rows.Close()
				return err
			}
			questions[quizID] = append(questions[quizID], question)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for index := range exams {
			exams[index].Questions = questions[exams[index].QuizID]
		}
		rows, err = tx.Query(ctx, `SELECT p.session_id,p.id,p.first_name || ' ' || p.last_name,COALESCE(p.student_id,''),p.status,COALESCE(p.score,0),COALESCE(p.max_score,0),a.question_id,a.is_correct FROM participants p JOIN sessions s ON s.id=p.session_id JOIN quizzes q ON q.id=s.quiz_id LEFT JOIN answers a ON a.participant_id=p.id WHERE q.class_id=$1 AND q.owner_id=$2 AND p.status IN ('submitted','did_not_start') ORDER BY p.session_id,p.id`, classID, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		var lastID int64
		for rows.Next() {
			var examID int64
			var attempt service.ClassAttempt
			var questionID *int64
			var correct *bool
			if err := rows.Scan(&examID, &attempt.ID, &attempt.Name, &attempt.StudentID, &attempt.Status, &attempt.Score, &attempt.MaxScore, &questionID, &correct); err != nil {
				return err
			}
			exam := &exams[examIndex[examID]]
			if attempt.ID != lastID {
				attempt.CorrectQuestions = map[int64]bool{}
				exam.Attempts = append(exam.Attempts, attempt)
				lastID = attempt.ID
			}
			if questionID != nil && correct != nil {
				exam.Attempts[len(exam.Attempts)-1].CorrectQuestions[*questionID] = *correct
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		result = service.CalculateClassAnalytics(exams)
		return nil
	})
	return class, result, translateNotFound(err)
}
