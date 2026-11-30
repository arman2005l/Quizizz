package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"quickquiz/internal/service"
)

var (
	ErrParticipantRemoved   = errors.New("participant removed")
	ErrParticipantFinalized = errors.New("participant finalized")
	ErrExamReleased         = errors.New("exam results released")
)

func (store *Quizzes) RemoveParticipant(ctx context.Context, owner QuizOwner, examID, participantID int64) error {
	err := pgx.BeginFunc(ctx, store.pool, func(tx pgx.Tx) error {
		var released bool
		err := tx.QueryRow(ctx, `SELECT s.released_at IS NOT NULL OR $4 >= s.entry_ends_at + s.duration_sec * interval '1 second' OR COALESCE(s.results_released_at <= $4,false) FROM sessions s JOIN quizzes q ON q.id=s.quiz_id WHERE s.id=$1 AND (q.owner_id=$2 OR q.temp_owner_id=$3) FOR UPDATE OF s`, examID, owner.AccountID, owner.InstantID, store.now()).Scan(&released)
		if err != nil {
			return err
		}
		if released {
			return ErrExamReleased
		}
		var status string
		var finalized *time.Time
		var tokenHash []byte
		err = tx.QueryRow(ctx, `SELECT status,finalized_at,token_hash FROM participants WHERE id=$1 AND session_id=$2 FOR UPDATE`, participantID, examID).Scan(&status, &finalized, &tokenHash)
		if err != nil {
			return err
		}
		if finalized != nil || status == "submitted" || status == "did_not_start" {
			return ErrParticipantFinalized
		}
		if _, err = tx.Exec(ctx, `INSERT INTO removed_participants(session_id,token_hash) VALUES($1,$2)`, examID, tokenHash); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM participants WHERE id=$1`, participantID)
		return err
	})
	if err == nil {
		store.Events.Publish(examID, service.ExamEvent{Kind: "participant_removed", ParticipantID: participantID})
	}
	return translateNotFound(err)
}

func (store *Quizzes) DeleteExam(ctx context.Context, owner QuizOwner, examID int64) error {
	err := pgx.BeginFunc(ctx, store.pool, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `SELECT s.id FROM sessions s JOIN quizzes q ON s.quiz_id=q.id WHERE s.id=$1 AND (q.owner_id=$2 OR q.temp_owner_id=$3) FOR UPDATE OF s`, examID, owner.AccountID, owner.InstantID).Scan(&id); err != nil {
			return err
		}
		student := store.Students()
		rows, err := tx.Query(ctx, `SELECT p.id FROM participants p JOIN sessions s ON s.id=p.session_id WHERE s.id=$1 AND p.user_id IS NOT NULL AND NOT p.snapshot_saved AND COALESCE(s.released_at,s.entry_ends_at+s.duration_sec*interval '1 second') <= $2`, examID, store.now())
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, _, _, err = student.finalizeTx(ctx, tx, id, true); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE id=$1`, examID)
		return err
	})
	if err != nil {
		return translateNotFound(err)
	}
	store.Events.Publish(examID, service.ExamEvent{Kind: "phase_changed"})
	return nil
}

func (store *Quizzes) ExportExam(ctx context.Context, owner QuizOwner, examID int64) (Exam, []service.ExportParticipant, error) {
	exam, err := store.LiveExam(ctx, owner, examID)
	if err != nil {
		return exam, nil, err
	}
	rows, err := store.pool.Query(ctx, `SELECT p.first_name || ' ' || p.last_name,COALESCE(p.student_id,''),p.status,p.score,p.max_score,p.started_at,p.submitted_at FROM participants p WHERE p.session_id=$1 ORDER BY p.id`, examID)
	if err != nil {
		return exam, nil, err
	}
	defer rows.Close()
	participants := []service.ExportParticipant{}
	for rows.Next() {
		var participant service.ExportParticipant
		if err := rows.Scan(&participant.Name, &participant.StudentID, &participant.Status, &participant.Score, &participant.MaxScore, &participant.StartedAt, &participant.SubmittedAt); err != nil {
			return exam, nil, err
		}
		participants = append(participants, participant)
	}
	return exam, participants, rows.Err()
}
