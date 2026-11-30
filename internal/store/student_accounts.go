package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"quickquiz/internal/store/db"
)

var ErrAlreadyLinked = errors.New("participant already linked")

func (a *Auth) RegisterStudent(ctx context.Context, email, hash string, token []byte, expires time.Time, code string, participant []byte) error {
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		id, err := a.queries.WithTx(tx).RegisterStudent(ctx, db.RegisterStudentParams{Email: email, PasswordHash: hash, TokenHash: tokenHash(token), ExpiresAt: timestamp(expires)})
		if err != nil || code == "" {
			return err
		}
		return NewStudentStore(a.pool).linkAttempt(ctx, tx, id, code, participant)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return ErrConflict
	}
	return err
}

func (a *Auth) StudentByEmail(ctx context.Context, email string) (int64, string, error) {
	row, err := a.queries.StudentByEmail(ctx, email)
	return row.ID, row.PasswordHash, translateNotFound(err)
}
func (a *Auth) Student(ctx context.Context, token []byte) (int64, error) {
	id, err := a.queries.StudentForSession(ctx, tokenHash(token))
	return id, translateNotFound(err)
}
func (a *Auth) NewStudentSession(ctx context.Context, id int64, token []byte, expires time.Time, code string, participant []byte) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := a.queries.WithTx(tx).CreateStudentSession(ctx, db.CreateStudentSessionParams{ID: id, TokenHash: tokenHash(token), ExpiresAt: timestamp(expires)}); err != nil {
			return err
		}
		if code == "" {
			return nil
		}
		return NewStudentStore(a.pool).linkAttempt(ctx, tx, id, code, participant)
	})
}
func (a *Auth) DeleteStudentSession(ctx context.Context, token []byte) error {
	return a.queries.DeleteStudentSession(ctx, tokenHash(token))
}

func (s *StudentStore) LinkAttempt(ctx context.Context, userID int64, code string, token []byte) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.linkAttempt(ctx, tx, userID, code, token) })
}
func (s *StudentStore) linkAttempt(ctx context.Context, tx pgx.Tx, userID int64, code string, token []byte) error {
	var examID, participantID int64
	var user *int64
	var linked bool
	var release time.Time
	if err := tx.QueryRow(ctx, `SELECT s.id,COALESCE(s.released_at,s.entry_ends_at+s.duration_sec*interval '1 second') FROM sessions s WHERE s.join_code=$1 FOR UPDATE`, code).Scan(&examID, &release); err != nil {
		return translateNotFound(err)
	}
	if err := tx.QueryRow(ctx, `SELECT id,user_id,account_linked FROM participants WHERE session_id=$1 AND token_hash=$2 FOR UPDATE`, examID, hashToken(token)).Scan(&participantID, &user, &linked); err != nil {
		return translateNotFound(err)
	}
	if linked && (user == nil || *user != userID) {
		return ErrAlreadyLinked
	}
	if !linked {
		if _, err := tx.Exec(ctx, `UPDATE participants SET user_id=$1,account_linked=true WHERE id=$2`, userID, participantID); err != nil {
			return err
		}
	}
	if !s.now().Before(release) {
		_, _, _, err := s.finalizeTx(ctx, tx, participantID, true)
		return err
	}
	return nil
}

// Snapshot creation only runs after release, and the marker prevents recreating a deleted copy.
func saveSnapshot(ctx context.Context, tx pgx.Tx, participantID int64, now time.Time) error {
	_, err := tx.Exec(ctx, `WITH saved AS (
		INSERT INTO student_results(user_id,source_participant_id,exam_title,quiz_title,exam_date,score,max_score,percent,status,questions)
		SELECT p.user_id,p.id,s.quiz_title,q.title,s.starts_at,COALESCE(p.score,0),COALESCE(p.max_score,0),
		COALESCE(100.0*p.score/NULLIF(p.max_score,0),0),p.status,
		COALESCE((SELECT jsonb_agg(jsonb_build_object(
			'id',qu.id,'prompt',qu.prompt,
			'options',(SELECT jsonb_agg(jsonb_build_object('id',format('q%s-o%s',qu.id,o.ordinality-1),'text',o.text) ORDER BY o.ordinality) FROM jsonb_array_elements_text(qu.options::jsonb) WITH ORDINALITY AS o(text,ordinality)),
			'chosen_option_id',a.response::jsonb->>'option_id','correct_option_id',format('q%s-o%s',qu.id,qu.correct::text),
			'is_correct',COALESCE(a.is_correct,false),'points_earned',CASE WHEN a.is_correct THEN qu.points ELSE 0 END,'points_possible',qu.points
		) ORDER BY qu.position) FROM questions qu LEFT JOIN answers a ON a.question_id=qu.id AND a.participant_id=p.id WHERE qu.quiz_id=s.quiz_id),'[]'::jsonb)
		FROM participants p JOIN sessions s ON s.id=p.session_id JOIN quizzes q ON q.id=s.quiz_id
		WHERE p.id=$1 AND p.user_id IS NOT NULL AND NOT p.snapshot_saved AND p.status IN ('submitted','did_not_start')
		AND COALESCE(s.released_at,s.entry_ends_at+s.duration_sec*interval '1 second') <= $2
		ON CONFLICT(source_participant_id) DO NOTHING RETURNING source_participant_id
	) UPDATE participants SET snapshot_saved=true WHERE id IN (SELECT source_participant_id FROM saved)`, participantID, now)
	return err
}

type SavedResult struct {
	ID        int64            `json:"id"`
	ExamTitle string           `json:"exam_title"`
	QuizTitle string           `json:"quiz_title"`
	ExamDate  time.Time        `json:"exam_date"`
	Score     int64            `json:"score"`
	MaxScore  int64            `json:"max_score"`
	Percent   float64          `json:"percent"`
	Status    string           `json:"status"`
	Questions []ResultQuestion `json:"questions,omitempty"`
}

func (s *StudentStore) ListResults(ctx context.Context, userID int64) ([]SavedResult, error) {
	if err := s.sweepLinked(ctx, userID); err != nil {
		return nil, err
	}
	rows, err := db.New(s.pool).ListStudentResults(ctx, userID)
	result := make([]SavedResult, 0, len(rows))
	for _, row := range rows {
		result = append(result, SavedResult{ID: row.ID, ExamTitle: row.ExamTitle, QuizTitle: row.QuizTitle, ExamDate: row.ExamDate.Time, Score: row.Score, MaxScore: row.MaxScore, Percent: row.Percent, Status: row.Status})
	}
	return result, err
}
func (s *StudentStore) GetResult(ctx context.Context, userID, id int64) (SavedResult, error) {
	row, err := db.New(s.pool).GetStudentResult(ctx, db.GetStudentResultParams{UserID: userID, ID: id})
	if err != nil {
		return SavedResult{}, translateNotFound(err)
	}
	result := SavedResult{ID: row.ID, ExamTitle: row.ExamTitle, QuizTitle: row.QuizTitle, ExamDate: row.ExamDate.Time, Score: row.Score, MaxScore: row.MaxScore, Percent: row.Percent, Status: row.Status}
	err = json.Unmarshal(row.Questions, &result.Questions)
	return result, err
}
func (s *StudentStore) DeleteResult(ctx context.Context, userID, id int64) error {
	n, err := db.New(s.pool).DeleteStudentResult(ctx, db.DeleteStudentResultParams{UserID: userID, ID: id})
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}
func (s *StudentStore) DeleteAccount(ctx context.Context, userID int64) error {
	n, err := db.New(s.pool).DeleteStudentAccount(ctx, userID)
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}
func (s *StudentStore) sweepLinked(ctx context.Context, userID int64) error {
	rows, err := s.pool.Query(ctx, `SELECT p.id FROM participants p JOIN sessions s ON s.id=p.session_id WHERE p.user_id IS NOT NULL AND ($1::bigint=0 OR p.user_id=$1) AND NOT p.snapshot_saved AND COALESCE(s.released_at,s.entry_ends_at+s.duration_sec*interval '1 second') <= $2`, userID, s.now())
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err = s.Finalize(ctx, id, true); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return nil
}
