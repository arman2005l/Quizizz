package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"quickquiz/internal/service"
)

var (
	ErrExamClosed        = errors.New("exam closed")
	ErrNameTaken         = errors.New("name taken")
	ErrStudentIDTaken    = errors.New("student id taken")
	ErrStudentIDRequired = errors.New("student id required")
	ErrNoAttempt         = errors.New("no attempt")
	ErrAlreadySubmitted  = errors.New("already submitted")
	ErrDeadline          = errors.New("deadline")
	ErrInvalidOption     = errors.New("invalid option")
	ErrResultsNotReady   = errors.New("results not ready")
	ErrResultsExpired    = errors.New("results expired")
)

type StudentStore struct {
	pool   *pgxpool.Pool
	now    func() time.Time
	grace  time.Duration
	events service.EventPublisher
}

func (s *StudentStore) publish(examID, participantID int64, kind string) {
	if s.events != nil {
		s.events.Publish(examID, service.ExamEvent{Kind: kind, ParticipantID: participantID})
	}
}

func NewStudentStore(pool *pgxpool.Pool) *StudentStore {
	return &StudentStore{pool: pool, now: time.Now, grace: 3 * time.Second}
}
func hashToken(token []byte) []byte           { sum := sha256.Sum256(token); return sum[:] }
func TokenCookieValue(token []byte) string    { return hex.EncodeToString(token) }
func ParseToken(value string) ([]byte, error) { return hex.DecodeString(value) }

type StudentState struct {
	ID                                                            int64
	SessionID                                                     int64
	TokenHash                                                     []byte
	FirstName, LastName                                           string
	StudentID                                                     *string
	ShuffleSeed                                                   int64
	StartedAt, Deadline, SubmittedAt                              *time.Time
	Title, Description                                            string
	EntryEndsAt, StartsAt                                         time.Time
	ResultsReleasedAt                                             *time.Time
	ReleasedAt                                                    *time.Time
	Status                                                        string
	Score, MaxScore                                               *int64
	DurationSec                                                   int32
	ShuffleQuestions, ShuffleChoices, AllowBack, RequireStudentID bool
}

func scanState(row pgx.Row) (StudentState, error) {
	var s StudentState
	var submitted, started, deadline, released *time.Time
	var studentID *string
	err := row.Scan(&s.ID, &s.SessionID, &s.TokenHash, &s.FirstName, &s.LastName, &studentID, &s.ShuffleSeed, &started, &deadline, &submitted, &s.Status, &s.Score, &s.MaxScore, &s.Title, &s.Description, &s.EntryEndsAt, &released, &s.ReleasedAt, &s.StartsAt, &s.DurationSec, &s.ShuffleQuestions, &s.ShuffleChoices, &s.AllowBack, &s.RequireStudentID)
	if err != nil {
		return s, err
	}
	s.StudentID = studentID
	s.StartedAt = started
	s.Deadline = deadline
	s.SubmittedAt = submitted
	s.ResultsReleasedAt = released
	return s, nil
}

const stateSQL = `SELECT p.id,p.session_id,p.token_hash,p.first_name,p.last_name,p.student_id,p.shuffle_seed,p.started_at,p.deadline,p.submitted_at,p.status,p.score,p.max_score,s.quiz_title,COALESCE(s.description,''),s.entry_ends_at,s.results_released_at,s.released_at,s.starts_at,s.duration_sec,s.shuffle_questions,s.shuffle_choices,s.allow_backtracking,s.require_student_id FROM participants p JOIN sessions s ON s.id=p.session_id WHERE p.token_hash=$1 AND s.join_code=$2`

func (s *StudentStore) State(ctx context.Context, code string, token []byte) (StudentState, error) {
	state, err := s.StateRaw(ctx, code, token)
	if err != nil {
		return state, translateNotFound(err)
	}
	if state.Status != "submitted" && state.Status != "did_not_start" {
		_, _ = s.Finalize(ctx, state.ID, false)
		state, err = s.StateRaw(ctx, code, token)
	}
	return state, err
}

func (s *StudentStore) StateRaw(ctx context.Context, code string, token []byte) (StudentState, error) {
	state, err := scanState(s.pool.QueryRow(ctx, stateSQL, hashToken(token), code))
	if errors.Is(err, pgx.ErrNoRows) {
		var removed bool
		if lookupErr := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM removed_participants p JOIN sessions s ON s.id=p.session_id WHERE s.join_code=$1 AND p.token_hash=$2)`, code, hashToken(token)).Scan(&removed); lookupErr != nil {
			return state, lookupErr
		}
		if removed {
			return state, ErrParticipantRemoved
		}
	}
	return state, translateNotFound(err)
}
func (s *StudentStore) Join(ctx context.Context, code, first, last, student string) ([]byte, StudentState, error) {
	n := service.NormalizeStudent(first + " " + last)
	if n == "" || service.NormalizeStudent(first) == "" || service.NormalizeStudent(last) == "" {
		return nil, StudentState{}, ErrExamClosed
	}
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM participants p JOIN sessions s ON s.id=p.session_id WHERE s.join_code=$1 AND p.normalized_name=$2)`, code, n).Scan(&exists)
	if err != nil {
		return nil, StudentState{}, err
	}
	if exists {
		return nil, StudentState{}, ErrNameTaken
	}
	nsid := service.NormalizeStudent(student)
	var required bool
	if err := s.pool.QueryRow(ctx, `SELECT require_student_id FROM sessions WHERE join_code=$1`, code).Scan(&required); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, StudentState{}, ErrExamClosed
		}
		return nil, StudentState{}, err
	}
	if required && nsid == "" {
		return nil, StudentState{}, ErrStudentIDRequired
	}
	if nsid != "" {
		err = s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM participants p JOIN sessions s ON s.id=p.session_id WHERE s.join_code=$1 AND p.normalized_student_id=$2)`, code, nsid).Scan(&exists)
		if err != nil {
			return nil, StudentState{}, err
		}
		if exists {
			return nil, StudentState{}, ErrStudentIDTaken
		}
	}
	token, err := service.RandomToken()
	if err != nil {
		return nil, StudentState{}, err
	}
	seed, err := service.RandomSeed()
	if err != nil {
		return nil, StudentState{}, err
	}
	var id int64
	err = s.pool.QueryRow(ctx, `INSERT INTO participants(session_id,first_name,last_name,student_id,normalized_name,normalized_student_id,token_hash,shuffle_seed) SELECT id,$2,$3,NULLIF($4,''),$5,NULLIF($6,''),$7,$8 FROM sessions WHERE join_code=$1 AND starts_at <= $9 AND entry_ends_at > $9 RETURNING id`, code, first, last, student, n, nsid, hashToken(token), seed, s.now()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, StudentState{}, ErrExamClosed
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "participants_normalized_name_idx" {
				return nil, StudentState{}, ErrNameTaken
			}
			if pgErr.ConstraintName == "participants_normalized_student_idx" {
				return nil, StudentState{}, ErrStudentIDTaken
			}
		}
		return nil, StudentState{}, err
	}
	state, err := s.State(ctx, code, token)
	if err == nil {
		s.publish(state.SessionID, state.ID, "participant_joined")
	}
	return token, state, err
}

type StudentQuestion struct {
	ID       int64           `json:"id"`
	Kind     string          `json:"kind"`
	Prompt   string          `json:"prompt"`
	Options  []StudentOption `json:"options"`
	Position int32           `json:"position"`
}
type StudentOption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func (s *StudentStore) Questions(ctx context.Context, state StudentState) ([]StudentQuestion, error) {
	rows, err := s.pool.Query(ctx, `SELECT q.id,q.position,q.kind,q.prompt,q.options FROM questions q WHERE q.quiz_id=(SELECT quiz_id FROM sessions WHERE id=$1) ORDER BY q.position`, state.SessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StudentQuestion{}
	for rows.Next() {
		var q StudentQuestion
		var raw []byte
		if err := rows.Scan(&q.ID, &q.Position, &q.Kind, &q.Prompt, &raw); err != nil {
			return nil, err
		}
		var opts []string
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, err
		}
		for i, text := range opts {
			q.Options = append(q.Options, StudentOption{ID: fmt.Sprintf("q%d-o%d", q.ID, i), Text: text})
		}
		out = append(out, q)
	}
	if state.ShuffleQuestions {
		out = service.Shuffle(out, state.ShuffleSeed)
	}
	if state.ShuffleChoices {
		for i := range out {
			out[i].Options = service.Shuffle(out[i].Options, state.ShuffleSeed+int64(out[i].ID))
		}
	}
	return out, rows.Err()
}
func (s *StudentStore) Start(ctx context.Context, state StudentState) (StudentState, error) {
	now := s.now()
	err := s.pool.QueryRow(ctx, `UPDATE participants SET started_at=COALESCE(started_at,$2),deadline=COALESCE(deadline,$2+s.duration_sec*interval '1 second'),status='in_progress' FROM sessions s WHERE participants.id=$1 AND participants.status IN ('not_started','in_progress') RETURNING participants.started_at,participants.deadline,participants.submitted_at`, state.ID, now).Scan(&state.StartedAt, &state.Deadline, &state.SubmittedAt)
	if err == nil {
		s.publish(state.SessionID, state.ID, "participant_started")
	}
	return state, err
}
func (s *StudentStore) Answer(ctx context.Context, state StudentState, qid int64, option string) error {
	var status string
	var deadline *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT status,deadline FROM participants WHERE id=$1`, state.ID).Scan(&status, &deadline); err != nil {
		return err
	}
	if status == "not_started" {
		return ErrNoAttempt
	}
	if status == "submitted" || status == "did_not_start" {
		return ErrAlreadySubmitted
	}
	if deadline == nil || s.now().After(deadline.Add(s.grace)) {
		return ErrDeadline
	}
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM questions q,jsonb_array_elements_text(q.options) WITH ORDINALITY o(text,idx) WHERE q.id=$1 AND q.quiz_id=(SELECT quiz_id FROM sessions WHERE id=$2) AND $3 = 'q'||q.id||'-o'||(o.idx-1))`, qid, state.SessionID, option).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidOption
	}
	result, err := s.pool.Exec(ctx, `INSERT INTO answers(participant_id,question_id,response,is_correct,answered_at) SELECT $1,$2,$3,false,$4 WHERE EXISTS (SELECT 1 FROM participants WHERE id=$1 AND status='in_progress' AND deadline + $5 * interval '1 second' >= $4) ON CONFLICT(participant_id,question_id) DO UPDATE SET response=EXCLUDED.response,answered_at=EXCLUDED.answered_at`, state.ID, qid, []byte(fmt.Sprintf(`{"option_id":%q}`, option)), s.now(), int(s.grace/time.Second))
	if err == nil && result.RowsAffected() == 0 {
		return ErrAlreadySubmitted
	}
	if err == nil {
		s.publish(state.SessionID, state.ID, "participant_progress")
	}
	return err
}
func (s *StudentStore) Submit(ctx context.Context, state StudentState) (StudentState, error) {
	_, err := s.Finalize(ctx, state.ID, true)
	return state, err
}

func (s *StudentStore) Finalize(ctx context.Context, participantID int64, force bool) (bool, error) {
	var finalized bool
	var changed bool
	var examID int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		finalized, changed, examID, err = s.finalizeTx(ctx, tx, participantID, force)
		return err
	})
	if err == nil && changed {
		s.publish(examID, participantID, "participant_finalized")
	}
	return finalized, err
}

func (s *StudentStore) finalizeTx(ctx context.Context, tx pgx.Tx, participantID int64, force bool) (finalized, changed bool, examID int64, err error) {
	err = func() error {
		var status string
		var started, deadline, submitted *time.Time
		var entryEnd, released *time.Time
		var duration int32
		err := tx.QueryRow(ctx, `SELECT p.status,p.started_at,p.deadline,p.submitted_at,s.entry_ends_at,s.released_at,s.duration_sec,s.id FROM participants p JOIN sessions s ON s.id=p.session_id WHERE p.id=$1 FOR UPDATE OF p`, participantID).Scan(&status, &started, &deadline, &submitted, &entryEnd, &released, &duration, &examID)
		if err != nil {
			return err
		}
		if status == "submitted" || status == "did_not_start" {
			finalized = true
			return nil
		}
		now := s.now()
		release := entryEnd.Add(time.Duration(duration) * time.Second)
		if released != nil {
			release = *released
		}
		if !force {
			if started == nil {
				if now.Before(release) {
					return nil
				}
			} else if deadline == nil || now.Before(deadline.Add(s.grace)) {
				return nil
			}
		}
		finalized = true
		changed = true
		finalAt := now
		if !force && deadline != nil {
			finalAt = *deadline
		}
		if started == nil {
			_, err = tx.Exec(ctx, `UPDATE participants SET status='did_not_start',submitted_at=NULL,finalized_at=$2,score=0,max_score=0 WHERE id=$1`, participantID, finalAt)
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE participants SET status='submitted',submitted_at=COALESCE(submitted_at,$2),finalized_at=$2 WHERE id=$1`, participantID, finalAt)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT a.question_id,a.response,q.correct,q.points FROM answers a JOIN questions q ON q.id=a.question_id WHERE a.participant_id=$1`, participantID)
		if err != nil {
			return err
		}
		type scoredAnswer struct {
			id      int64
			correct bool
		}
		var updates []scoredAnswer
		defer rows.Close()
		var score, max int64
		for rows.Next() {
			var qid int64
			var response, correct []byte
			var points int32
			if err = rows.Scan(&qid, &response, &correct, &points); err != nil {
				return err
			}
			max += int64(points)
			var choice struct {
				OptionID string `json:"option_id"`
			}
			_ = json.Unmarshal(response, &choice)
			var correctIndex int
			_ = json.Unmarshal(correct, &correctIndex)
			want := fmt.Sprintf("q%d-o%d", qid, correctIndex)
			ok := choice.OptionID == want
			if ok {
				score += int64(points)
			}
			updates = append(updates, scoredAnswer{qid, ok})
		}
		if err = rows.Err(); err != nil {
			return err
		}
		rows.Close()
		for _, update := range updates {
			if _, err = tx.Exec(ctx, `UPDATE answers SET is_correct=$3 WHERE participant_id=$1 AND question_id=$2`, participantID, update.id, update.correct); err != nil {
				return err
			}
		}
		var total int64
		if err = tx.QueryRow(ctx, `SELECT COALESCE(sum(points),0) FROM questions WHERE quiz_id=(SELECT quiz_id FROM sessions WHERE id=(SELECT session_id FROM participants WHERE id=$1))`, participantID).Scan(&total); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE participants SET score=$2,max_score=$3 WHERE id=$1`, participantID, score, total); err != nil {
			return err
		}
		return nil
	}()
	if err == nil && finalized {
		err = saveSnapshot(ctx, tx, participantID, s.now())
	}
	return
}
func (s *StudentStore) Count(ctx context.Context, sessionID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM participants WHERE session_id=$1`, sessionID).Scan(&n)
	return n, err
}
func (s *StudentStore) Sweep(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT p.id FROM participants p JOIN sessions s ON s.id=p.session_id WHERE p.status NOT IN ('submitted','did_not_start') AND (p.deadline IS NOT NULL AND p.deadline + $1 * interval '1 second' < $2 OR p.deadline IS NULL AND COALESCE(s.released_at,s.entry_ends_at+s.duration_sec*interval '1 second') <= $2)`, int(s.grace/time.Second), s.now())
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err = s.Finalize(ctx, id, false); err != nil {
			return err
		}
	}
	return s.sweepLinked(ctx, 0)
}
func (s *StudentStore) ExtendInstantRetention(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE quizzes q SET expires_at=GREATEST(q.expires_at, r.release_at + interval '24 hours') FROM (SELECT s.quiz_id,COALESCE(s.released_at,s.entry_ends_at+s.duration_sec*interval '1 second') AS release_at FROM sessions s) r WHERE q.id=r.quiz_id AND q.temp_owner_id IS NOT NULL`)
	return err
}

type ResultOption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type ResultQuestion struct {
	ID             int64          `json:"id"`
	Prompt         string         `json:"prompt"`
	Options        []ResultOption `json:"options"`
	Chosen         *string        `json:"chosen_option_id"`
	Correct        string         `json:"correct_option_id"`
	IsCorrect      bool           `json:"is_correct"`
	PointsEarned   int64          `json:"points_earned"`
	PointsPossible int64          `json:"points_possible"`
}
type StudentResult struct {
	Score     int64            `json:"score"`
	MaxScore  int64            `json:"max_score"`
	Percent   float64          `json:"percent"`
	Status    string           `json:"status"`
	Questions []ResultQuestion `json:"questions"`
}

func (s *StudentStore) Results(ctx context.Context, state StudentState) (StudentResult, error) {
	now := s.now()
	release := state.EntryEndsAt.Add(time.Duration(state.DurationSec) * time.Second)
	if state.ReleasedAt != nil {
		release = *state.ReleasedAt
	}
	if now.Before(release) {
		return StudentResult{}, ErrResultsNotReady
	}
	if state.Status != "submitted" && state.Status != "did_not_start" {
		if _, err := s.Finalize(ctx, state.ID, true); err != nil {
			return StudentResult{}, err
		}
		if err := s.pool.QueryRow(ctx, `SELECT status,score,max_score FROM participants WHERE id=$1`, state.ID).Scan(&state.Status, &state.Score, &state.MaxScore); err != nil {
			return StudentResult{}, err
		}
	} else {
		if _, err := s.Finalize(ctx, state.ID, true); err != nil {
			return StudentResult{}, err
		}
	}
	var score, max int64
	if state.Score != nil {
		score = *state.Score
	}
	if state.MaxScore != nil {
		max = *state.MaxScore
	}
	result := StudentResult{Score: score, MaxScore: max, Status: state.Status}
	if max > 0 {
		result.Percent = float64(score) * 100 / float64(max)
	}
	rows, err := s.pool.Query(ctx, `SELECT q.id,q.prompt,q.options,q.correct,q.points,a.response,a.is_correct FROM questions q LEFT JOIN answers a ON a.question_id=q.id AND a.participant_id=$1 WHERE q.quiz_id=(SELECT quiz_id FROM sessions WHERE id=$2) ORDER BY q.position`, state.ID, state.SessionID)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var q ResultQuestion
		var raw, correct []byte
		var points int32
		var response []byte
		var isCorrect *bool
		if err = rows.Scan(&q.ID, &q.Prompt, &raw, &correct, &points, &response, &isCorrect); err != nil {
			return result, err
		}
		var opts []string
		_ = json.Unmarshal(raw, &opts)
		for i, text := range opts {
			q.Options = append(q.Options, ResultOption{ID: fmt.Sprintf("q%d-o%d", q.ID, i), Text: text})
		}
		var idx int
		_ = json.Unmarshal(correct, &idx)
		q.Correct = fmt.Sprintf("q%d-o%d", q.ID, idx)
		q.PointsPossible = int64(points)
		if isCorrect != nil {
			q.IsCorrect = *isCorrect
			q.PointsEarned = int64(points)
			var choice struct {
				OptionID string `json:"option_id"`
			}
			_ = json.Unmarshal(response, &choice)
			q.Chosen = &choice.OptionID
			if !q.IsCorrect {
				q.PointsEarned = 0
			}
		}
		result.Questions = append(result.Questions, q)
	}
	return result, rows.Err()
}
