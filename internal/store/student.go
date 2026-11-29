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
)

type StudentStore struct {
	pool  *pgxpool.Pool
	now   func() time.Time
	grace time.Duration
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
	DurationSec                                                   int32
	ShuffleQuestions, ShuffleChoices, AllowBack, RequireStudentID bool
}

func scanState(row pgx.Row) (StudentState, error) {
	var s StudentState
	var submitted, started, deadline, released *time.Time
	var studentID *string
	err := row.Scan(&s.ID, &s.SessionID, &s.TokenHash, &s.FirstName, &s.LastName, &studentID, &s.ShuffleSeed, &started, &deadline, &submitted, &s.Title, &s.Description, &s.EntryEndsAt, &released, &s.StartsAt, &s.DurationSec, &s.ShuffleQuestions, &s.ShuffleChoices, &s.AllowBack, &s.RequireStudentID)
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

const stateSQL = `SELECT p.id,p.session_id,p.token_hash,p.first_name,p.last_name,p.student_id,p.shuffle_seed,p.started_at,p.deadline,p.submitted_at,s.quiz_title,COALESCE(s.description,''),s.entry_ends_at,s.results_released_at,s.starts_at,s.duration_sec,s.shuffle_questions,s.shuffle_choices,s.allow_backtracking,s.require_student_id FROM participants p JOIN sessions s ON s.id=p.session_id WHERE p.token_hash=$1 AND s.join_code=$2`

func (s *StudentStore) State(ctx context.Context, code string, token []byte) (StudentState, error) {
	state, err := scanState(s.pool.QueryRow(ctx, stateSQL, hashToken(token), code))
	if err != nil {
		return state, translateNotFound(err)
	}
	if state.SubmittedAt == nil && state.Deadline != nil && s.now().After(state.Deadline.Add(s.grace)) {
		_, _ = s.pool.Exec(ctx, `UPDATE participants SET submitted_at=deadline WHERE id=$1 AND submitted_at IS NULL`, state.ID)
		t := *state.Deadline
		state.SubmittedAt = &t
	}
	return state, nil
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
	err := s.pool.QueryRow(ctx, `UPDATE participants SET started_at=COALESCE(started_at,$2),deadline=COALESCE(deadline,$2+s.duration_sec*interval '1 second') FROM sessions s WHERE participants.id=$1 RETURNING participants.started_at,participants.deadline,participants.submitted_at`, state.ID, now).Scan(&state.StartedAt, &state.Deadline, &state.SubmittedAt)
	return state, err
}
func (s *StudentStore) Answer(ctx context.Context, state StudentState, qid int64, option string) error {
	if state.StartedAt == nil {
		return ErrNoAttempt
	}
	if state.SubmittedAt != nil {
		return ErrAlreadySubmitted
	}
	if s.now().After(state.Deadline.Add(s.grace)) {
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
	_, err = s.pool.Exec(ctx, `INSERT INTO answers(participant_id,question_id,response,is_correct,answered_at) VALUES($1,$2,$3,false,$4) ON CONFLICT(participant_id,question_id) DO UPDATE SET response=EXCLUDED.response,answered_at=EXCLUDED.answered_at`, state.ID, qid, []byte(fmt.Sprintf(`{"option_id":%q}`, option)), s.now())
	return err
}
func (s *StudentStore) Submit(ctx context.Context, state StudentState) (StudentState, error) {
	err := s.pool.QueryRow(ctx, `UPDATE participants SET submitted_at=COALESCE(submitted_at,COALESCE(deadline,$2)) WHERE id=$1 RETURNING submitted_at`, state.ID, s.now()).Scan(&state.SubmittedAt)
	return state, err
}
func (s *StudentStore) Count(ctx context.Context, sessionID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM participants WHERE session_id=$1`, sessionID).Scan(&n)
	return n, err
}
