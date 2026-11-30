package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"quickquiz/internal/service"
)

func (store *Quizzes) Analytics(ctx context.Context, owner QuizOwner, examID int64) (service.Analytics, error) {
	var result service.Analytics
	err := pgx.BeginTxFunc(ctx, store.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var quizID int64
		if err := tx.QueryRow(ctx, `SELECT s.quiz_id FROM sessions s JOIN quizzes q ON q.id=s.quiz_id WHERE s.id=$1 AND (q.owner_id=$2 OR q.temp_owner_id=$3)`, examID, owner.AccountID, owner.InstantID).Scan(&quizID); err != nil {
			return err
		}
		questions := []service.AnalyticsQuestion{}
		rows, err := tx.Query(ctx, `SELECT id,prompt,options,correct FROM questions WHERE quiz_id=$1 ORDER BY position,id`, quizID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var question service.AnalyticsQuestion
			var options, correct []byte
			if err := rows.Scan(&question.ID, &question.Text, &options, &correct); err != nil {
				return err
			}
			if err := json.Unmarshal(options, &question.Options); err != nil {
				return err
			}
			if err := json.Unmarshal(correct, &question.Correct); err != nil {
				return err
			}
			questions = append(questions, question)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()
		rows, err = tx.Query(ctx, `SELECT p.id,p.status,COALESCE(p.score,0),COALESCE(p.max_score,0),a.question_id,a.response FROM participants p LEFT JOIN answers a ON a.participant_id=p.id WHERE p.session_id=$1 AND p.status IN ('submitted','did_not_start') ORDER BY p.id`, examID)
		if err != nil {
			return err
		}
		defer rows.Close()
		attempts := []service.AttemptStat{}
		var previous int64
		for rows.Next() {
			var id int64
			var questionID *int64
			var response []byte
			var attempt service.AttemptStat
			if err := rows.Scan(&id, &attempt.Status, &attempt.Score, &attempt.MaxScore, &questionID, &response); err != nil {
				return err
			}
			if len(attempts) == 0 || id != previous {
				attempt.Answers = map[int64]int{}
				attempts = append(attempts, attempt)
				previous = id
			}
			if questionID != nil {
				var choice struct {
					OptionID string `json:"option_id"`
				}
				if err := json.Unmarshal(response, &choice); err != nil {
					return err
				}
				suffix, ok := strings.CutPrefix(choice.OptionID, fmt.Sprintf("q%d-o", *questionID))
				if index, err := strconv.Atoi(suffix); ok && err == nil {
					attempts[len(attempts)-1].Answers[*questionID] = index
				}
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		result = service.CalculateAnalytics(attempts, questions)
		return nil
	})
	return result, translateNotFound(err)
}
