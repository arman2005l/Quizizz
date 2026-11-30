package store

import (
	"context"
	"quickquiz/internal/service"
	"time"
)

type LiveParticipant struct {
	ID            int64      `json:"id"`
	FirstName     string     `json:"first_name"`
	LastName      string     `json:"last_name"`
	StudentID     *string    `json:"student_id"`
	SubmittedAt   *time.Time `json:"submitted_at"`
	Status        string     `json:"status"`
	AnsweredCount int64      `json:"answered_count"`
	Score         *int64     `json:"score"`
	MaxScore      *int64     `json:"max_score"`
}

type LiveSnapshot struct {
	Exam         Exam              `json:"exam"`
	Phase        service.Phase     `json:"phase"`
	Participants []LiveParticipant `json:"participants"`
	Counts       map[string]int    `json:"counts"`
}

func (store *Quizzes) LiveExam(ctx context.Context, owner QuizOwner, examID int64) (Exam, error) {
	var quizID int64
	err := store.pool.QueryRow(ctx, `SELECT s.quiz_id FROM sessions s JOIN quizzes q ON q.id=s.quiz_id WHERE s.id=$1 AND (q.owner_id=$2 OR q.temp_owner_id=$3)`, examID, owner.AccountID, owner.InstantID).Scan(&quizID)
	if err != nil {
		return Exam{}, translateNotFound(err)
	}
	return store.Exam(ctx, owner, quizID, examID, false)
}

const liveParticipantsSQL = `SELECT p.id,p.first_name,p.last_name,p.student_id,p.submitted_at,p.status,(SELECT count(*) FROM answers a WHERE a.participant_id=p.id),p.score,p.max_score FROM participants p WHERE p.session_id=$1`

func (store *Quizzes) LiveSnapshot(ctx context.Context, owner QuizOwner, examID int64) (LiveSnapshot, error) {
	exam, err := store.LiveExam(ctx, owner, examID)
	if err != nil {
		return LiveSnapshot{}, err
	}
	out := LiveSnapshot{Exam: exam, Phase: exam.Phase, Participants: []LiveParticipant{}, Counts: map[string]int{"total": 0, "not_started": 0, "in_progress": 0, "submitted": 0, "did_not_start": 0}}
	rows, err := store.pool.Query(ctx, liveParticipantsSQL+` ORDER BY p.id`, examID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var participant LiveParticipant
		if err := rows.Scan(&participant.ID, &participant.FirstName, &participant.LastName, &participant.StudentID, &participant.SubmittedAt, &participant.Status, &participant.AnsweredCount, &participant.Score, &participant.MaxScore); err != nil {
			return out, err
		}
		out.Participants = append(out.Participants, participant)
		out.Counts[participant.Status]++
		out.Counts["total"]++
	}
	return out, rows.Err()
}

func (store *Quizzes) LiveParticipant(ctx context.Context, examID, participantID int64) (LiveParticipant, error) {
	var participant LiveParticipant
	err := store.pool.QueryRow(ctx, liveParticipantsSQL+` AND p.id=$2`, examID, participantID).Scan(&participant.ID, &participant.FirstName, &participant.LastName, &participant.StudentID, &participant.SubmittedAt, &participant.Status, &participant.AnsweredCount, &participant.Score, &participant.MaxScore)
	return participant, translateNotFound(err)
}
