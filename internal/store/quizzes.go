package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"quickquiz/internal/service"
	"quickquiz/internal/store/db"
)

var (
	ErrQuizLocked          = errors.New("quiz locked")
	ErrEmptyQuiz           = errors.New("empty quiz")
	ErrQuestionLimit       = errors.New("question limit")
	ErrInvalidOrder        = errors.New("invalid question order")
	ErrJoinCodeUnavailable = errors.New("join code unavailable")
)

type QuizOwner struct {
	AccountID, InstantID pgtype.Int8
}

type Quizzes struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	code    func() (string, error)
	now     func() time.Time
	Events  *service.EventHub
}

func NewQuizzes(pool *pgxpool.Pool) *Quizzes {
	return &Quizzes{pool: pool, queries: db.New(pool), code: service.NewJoinCode, now: time.Now, Events: service.NewEventHub()}
}

func (store *Quizzes) Students() *StudentStore {
	student := NewStudentStore(store.pool)
	student.events = store.Events
	return student
}
func (store *Quizzes) ParticipantCount(ctx context.Context, owner QuizOwner, quizID, examID int64) (int64, error) {
	var n int64
	err := store.pool.QueryRow(ctx, `SELECT count(*) FROM participants p JOIN sessions s ON s.id=p.session_id JOIN quizzes q ON q.id=s.quiz_id WHERE s.id=$1 AND q.id=$2 AND (q.owner_id=$3 OR q.temp_owner_id=$4)`, examID, quizID, owner.AccountID, owner.InstantID).Scan(&n)
	return n, translateNotFound(err)
}

type ParticipantReportRow struct {
	FirstName   string     `json:"first_name"`
	LastName    string     `json:"last_name"`
	StudentID   *string    `json:"student_id"`
	Status      string     `json:"status"`
	StartedAt   *time.Time `json:"started_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Score       *int64     `json:"score"`
	MaxScore    *int64     `json:"max_score"`
}
type ParticipantReport struct {
	Participants []ParticipantReportRow `json:"participants"`
	Summary      map[string]any         `json:"summary"`
}

func (store *Quizzes) ParticipantReport(ctx context.Context, owner QuizOwner, quizID, examID int64) (ParticipantReport, error) {
	var out ParticipantReport
	if _, err := store.Exam(ctx, owner, quizID, examID, false); err != nil {
		return out, err
	}
	rows, err := store.pool.Query(ctx, `SELECT p.first_name,p.last_name,p.student_id,p.status,p.started_at,p.submitted_at,p.score,p.max_score FROM participants p JOIN sessions s ON s.id=p.session_id JOIN quizzes q ON q.id=s.quiz_id WHERE s.id=$1 AND q.id=$2 AND (q.owner_id=$3 OR q.temp_owner_id=$4) ORDER BY p.id`, examID, quizID, owner.AccountID, owner.InstantID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Participants = []ParticipantReportRow{}
	counts := map[string]int{"not_started": 0, "in_progress": 0, "submitted": 0, "did_not_start": 0}
	var total float64
	var scored int
	for rows.Next() {
		var p ParticipantReportRow
		if err = rows.Scan(&p.FirstName, &p.LastName, &p.StudentID, &p.Status, &p.StartedAt, &p.SubmittedAt, &p.Score, &p.MaxScore); err != nil {
			return out, err
		}
		out.Participants = append(out.Participants, p)
		counts[p.Status]++
		if p.Score != nil && p.MaxScore != nil && *p.MaxScore > 0 {
			total += float64(*p.Score) * 100 / float64(*p.MaxScore)
			scored++
		}
	}
	out.Summary = map[string]any{"counts": counts, "average_percent": func() float64 {
		if scored == 0 {
			return 0
		}
		return total / float64(scored)
	}()}
	return out, rows.Err()
}
func (store *Quizzes) ReleaseResults(ctx context.Context, owner QuizOwner, quizID, examID int64) error {
	student := store.Students()
	err := pgx.BeginFunc(ctx, store.pool, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `SELECT s.id FROM sessions s JOIN quizzes q ON q.id=s.quiz_id WHERE s.id=$1 AND q.id=$2 AND (q.owner_id=$3 OR q.temp_owner_id=$4) FOR UPDATE OF s`, examID, quizID, owner.AccountID, owner.InstantID).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET released_at=COALESCE(released_at,$2),entry_ends_at=LEAST(entry_ends_at,GREATEST(starts_at,$2)) WHERE id=$1`, examID, store.now()); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id FROM participants WHERE session_id=$1 ORDER BY id`, examID)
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
		return nil
	})
	if err == nil {
		store.Events.Publish(examID, service.ExamEvent{Kind: "phase_changed"})
	}
	return translateNotFound(err)
}

type Quiz struct {
	ID      int64  `json:"id"`
	ClassID *int64 `json:"class_id"`
	service.QuizInput
}

type Question struct {
	ID       int64 `json:"id"`
	Position int32 `json:"position"`
	service.QuestionInput
}

type QuizDetail struct {
	Quiz
	Locked    bool       `json:"locked"`
	Questions []Question `json:"questions"`
}

type Exam struct {
	ID     int64 `json:"id"`
	QuizID int64 `json:"quiz_id"`
	service.QuizInput
	JoinCode         string        `json:"join_code"`
	StartsAt         time.Time     `json:"starts_at"`
	EntryEndsAt      time.Time     `json:"entry_ends_at"`
	ServerTime       time.Time     `json:"server_time"`
	Phase            service.Phase `json:"phase"`
	ParticipantCount int64         `json:"participant_count"`
	AveragePercent   *float64      `json:"average_percent"`
}

type ResolvedExam struct {
	Exists   bool   `json:"exists"`
	Joinable bool   `json:"joinable"`
	Title    string `json:"title,omitempty"`
}

func quizView(row db.Quiz) Quiz {
	var classID *int64
	if row.ClassID.Valid {
		classID = &row.ClassID.Int64
	}
	return Quiz{ID: row.ID, ClassID: classID, QuizInput: service.QuizInput{
		Title: row.Title, EntryWindowSec: row.EntryWindowSec, DurationSec: row.DurationSec,
		ShuffleQuestions: row.ShuffleQuestions, ShuffleChoices: row.ShuffleChoices,
		AllowBack: row.AllowBacktracking, RequireStudentID: row.RequireStudentID,
	}}
}

func questionView(row db.Question) (Question, error) {
	view := Question{ID: row.ID, Position: row.Position, QuestionInput: service.QuestionInput{
		Kind: row.Kind, Prompt: row.Prompt, Points: row.Points,
	}}
	if err := json.Unmarshal(row.Options, &view.Options); err != nil {
		return Question{}, err
	}
	return view, json.Unmarshal(row.Correct, &view.CorrectIndex)
}

func examView(row db.Session, now time.Time) Exam {
	times := service.ExamTimes{StartsAt: row.StartsAt.Time, EntryEndsAt: row.EntryEndsAt.Time,
		Duration: time.Duration(row.DurationSec) * time.Second, ResultsReleasedAt: row.ResultsReleasedAt.Time}
	return Exam{ID: row.ID, QuizID: row.QuizID, JoinCode: row.JoinCode,
		StartsAt: times.StartsAt.UTC(), EntryEndsAt: times.EntryEndsAt.UTC(), ServerTime: now.UTC(), Phase: times.PhaseAt(now),
		QuizInput: service.QuizInput{Title: row.QuizTitle, EntryWindowSec: row.EntryWindowSec, DurationSec: row.DurationSec,
			ShuffleQuestions: row.ShuffleQuestions, ShuffleChoices: row.ShuffleChoices,
			AllowBack: row.AllowBacktracking, RequireStudentID: row.RequireStudentID},
	}
}

type quizAccess int

const (
	readQuiz quizAccess = iota
	writeQuiz
	writeQuestions
)

func withQuiz[Result any](ctx context.Context, store *Quizzes, owner QuizOwner, id int64, access quizAccess,
	work func(*db.Queries, db.Quiz) (Result, error),
) (result Result, err error) {
	err = pgx.BeginFunc(ctx, store.pool, func(tx pgx.Tx) error {
		queries := store.queries.WithTx(tx)
		var quiz db.Quiz
		var err error
		if access == readQuiz {
			quiz, err = queries.ReadOwnedQuiz(ctx, db.ReadOwnedQuizParams{ID: id, OwnerID: owner.AccountID, TempOwnerID: owner.InstantID})
		} else {
			quiz, err = queries.LockOwnedQuiz(ctx, db.LockOwnedQuizParams{ID: id, OwnerID: owner.AccountID, TempOwnerID: owner.InstantID})
		}
		if err != nil {
			return err
		}
		if access == writeQuestions {
			locked, err := queries.QuizHasExams(ctx, id)
			if err != nil {
				return err
			}
			if locked {
				return ErrQuizLocked
			}
		}
		result, err = work(queries, quiz)
		return err
	})
	return result, translateNotFound(err)
}

func (store *Quizzes) List(ctx context.Context, owner QuizOwner) ([]Quiz, error) {
	rows, err := store.queries.ListOwnedQuizzes(ctx, db.ListOwnedQuizzesParams{OwnerID: owner.AccountID, TempOwnerID: owner.InstantID})
	result := make([]Quiz, 0, len(rows))
	for _, row := range rows {
		quiz := quizView(row)
		_ = store.pool.QueryRow(ctx, `SELECT COALESCE(description,'') FROM quizzes WHERE id=$1`, row.ID).Scan(&quiz.Description)
		result = append(result, quiz)
	}
	return result, err
}

func (store *Quizzes) Create(ctx context.Context, owner QuizOwner, input service.QuizInput) (Quiz, error) {
	row, err := store.queries.CreateQuiz(ctx, db.CreateQuizParams{
		OwnerID: owner.AccountID, TempOwnerID: owner.InstantID, Title: input.Title,
		EntryWindowSec: input.EntryWindowSec, DurationSec: input.DurationSec, ShuffleQuestions: input.ShuffleQuestions,
		ShuffleChoices: input.ShuffleChoices, AllowBacktracking: input.AllowBack, RequireStudentID: input.RequireStudentID,
	})
	if err == nil {
		_, err = store.pool.Exec(ctx, `UPDATE quizzes SET description=NULLIF($1,'') WHERE id=$2`, service.NormalizeDescription(input.Description), row.ID)
	}
	result := quizView(row)
	result.Description = service.NormalizeDescription(input.Description)
	return result, translateNotFound(err)
}

func (store *Quizzes) Get(ctx context.Context, owner QuizOwner, id int64) (QuizDetail, error) {
	result, err := withQuiz(ctx, store, owner, id, readQuiz, func(queries *db.Queries, quiz db.Quiz) (QuizDetail, error) {
		locked, err := queries.QuizHasExams(ctx, id)
		if err != nil {
			return QuizDetail{}, err
		}
		rows, err := queries.ListQuestions(ctx, id)
		detail := QuizDetail{Quiz: quizView(quiz), Locked: locked, Questions: make([]Question, 0, len(rows))}
		if err != nil {
			return detail, err
		}
		for _, row := range rows {
			question, err := questionView(row)
			if err != nil {
				return detail, err
			}
			detail.Questions = append(detail.Questions, question)
		}
		return detail, nil
	})
	if err == nil {
		var description *string
		if queryErr := store.pool.QueryRow(ctx, `SELECT description FROM quizzes WHERE id=$1`, id).Scan(&description); queryErr != nil {
			return result, queryErr
		}
		if description != nil {
			result.Description = *description
		}
	}
	return result, err
}

func (store *Quizzes) Update(ctx context.Context, owner QuizOwner, id int64, input service.QuizInput) (Quiz, error) {
	result, err := withQuiz(ctx, store, owner, id, writeQuiz, func(queries *db.Queries, _ db.Quiz) (Quiz, error) {
		row, err := queries.UpdateQuiz(ctx, db.UpdateQuizParams{
			ID: id, Title: input.Title, EntryWindowSec: input.EntryWindowSec, DurationSec: input.DurationSec,
			ShuffleQuestions: input.ShuffleQuestions, ShuffleChoices: input.ShuffleChoices,
			AllowBacktracking: input.AllowBack, RequireStudentID: input.RequireStudentID,
		})
		result := quizView(row)
		return result, err
	})
	if err == nil {
		result.Description = service.NormalizeDescription(input.Description)
		_, err = store.pool.Exec(ctx, `UPDATE quizzes SET description=NULLIF($1,'') WHERE id=$2`, result.Description, id)
	}
	return result, err
}

func (store *Quizzes) Delete(ctx context.Context, owner QuizOwner, id int64) error {
	_, err := withQuiz(ctx, store, owner, id, writeQuestions, func(queries *db.Queries, _ db.Quiz) (struct{}, error) {
		return struct{}{}, queries.DeleteQuiz(ctx, id)
	})
	return err
}

func (store *Quizzes) Duplicate(ctx context.Context, owner QuizOwner, id int64) (Quiz, error) {
	result, err := withQuiz(ctx, store, owner, id, readQuiz, func(queries *db.Queries, _ db.Quiz) (Quiz, error) {
		copy, err := queries.DuplicateQuiz(ctx, id)
		if err != nil {
			return Quiz{}, err
		}
		return quizView(copy), queries.DuplicateQuestions(ctx, db.DuplicateQuestionsParams{NewQuizID: copy.ID, SourceQuizID: id})
	})
	if err == nil {
		_ = store.pool.QueryRow(ctx, `SELECT COALESCE(description,'') FROM quizzes WHERE id=$1`, id).Scan(&result.Description)
		_, err = store.pool.Exec(ctx, `UPDATE quizzes SET description=NULLIF($1,'') WHERE id=$2`, result.Description, result.ID)
	}
	return result, err
}

func (store *Quizzes) SaveQuestion(ctx context.Context, owner QuizOwner, quizID, questionID int64, input service.QuestionInput) (Question, error) {
	return withQuiz(ctx, store, owner, quizID, writeQuestions, func(queries *db.Queries, _ db.Quiz) (Question, error) {
		var row db.Question
		var err error
		options, _ := json.Marshal(input.Options)
		correct, _ := json.Marshal(input.CorrectIndex)
		if questionID == 0 {
			rows, err := queries.ListQuestions(ctx, quizID)
			if err != nil {
				return Question{}, err
			}
			if len(rows) >= service.MaxQuestions {
				return Question{}, ErrQuestionLimit
			}
			position := int32(0)
			if len(rows) != 0 {
				position = rows[len(rows)-1].Position + 1
			}
			row, err = queries.CreateQuestion(ctx, db.CreateQuestionParams{
				QuizID: quizID, Position: position, Kind: input.Kind, Prompt: input.Prompt,
				Options: options, Correct: correct, Points: input.Points,
			})
			if err != nil {
				return Question{}, err
			}
		} else {
			row, err = queries.UpdateQuestion(ctx, db.UpdateQuestionParams{
				QuizID: quizID, ID: questionID, Kind: input.Kind, Prompt: input.Prompt,
				Options: options, Correct: correct, Points: input.Points,
			})
			if err != nil {
				return Question{}, err
			}
		}
		return questionView(row)
	})
}

func (store *Quizzes) DeleteQuestion(ctx context.Context, owner QuizOwner, quizID, questionID int64) error {
	_, err := withQuiz(ctx, store, owner, quizID, writeQuestions, func(queries *db.Queries, _ db.Quiz) (struct{}, error) {
		count, err := queries.DeleteQuestion(ctx, db.DeleteQuestionParams{QuizID: quizID, ID: questionID})
		if err == nil && count == 0 {
			return struct{}{}, ErrNotFound
		}
		return struct{}{}, err
	})
	return err
}

func (store *Quizzes) Reorder(ctx context.Context, owner QuizOwner, quizID int64, ids []int64) error {
	_, err := withQuiz(ctx, store, owner, quizID, writeQuestions, func(queries *db.Queries, _ db.Quiz) (struct{}, error) {
		rows, err := queries.ListQuestions(ctx, quizID)
		if err != nil {
			return struct{}{}, err
		}
		if len(rows) != len(ids) {
			return struct{}{}, ErrInvalidOrder
		}
		pending := make(map[int64]bool, len(rows))
		for _, row := range rows {
			pending[row.ID] = true
		}
		for _, id := range ids {
			if !pending[id] {
				return struct{}{}, ErrInvalidOrder
			}
			delete(pending, id)
		}
		return struct{}{}, queries.ReorderQuestions(ctx, db.ReorderQuestionsParams{QuizID: quizID, QuestionIds: ids})
	})
	return err
}

func (store *Quizzes) Start(ctx context.Context, owner QuizOwner, quizID int64, descriptions ...string) (Exam, error) {
	description := ""
	if len(descriptions) > 0 {
		description = descriptions[0]
	}
	return store.start(ctx, owner, quizID, description, len(descriptions) > 0)
}

func (store *Quizzes) StartOverride(ctx context.Context, owner QuizOwner, quizID int64, description string) (Exam, error) {
	return store.start(ctx, owner, quizID, description, true)
}

func (store *Quizzes) start(ctx context.Context, owner QuizOwner, quizID int64, description string, override bool) (Exam, error) {
	result, err := withQuiz(ctx, store, owner, quizID, writeQuiz, func(queries *db.Queries, _ db.Quiz) (Exam, error) {
		rows, err := queries.ListQuestions(ctx, quizID)
		if err != nil {
			return Exam{}, err
		}
		if len(rows) == 0 {
			return Exam{}, ErrEmptyQuiz
		}
		for range 10 {
			code, err := store.code()
			if err != nil {
				return Exam{}, err
			}
			row, err := queries.CreateExam(ctx, db.CreateExamParams{QuizID: quizID, JoinCode: code, StartsAt: timestamp(store.now())})
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return examView(row, store.now()), err
		}
		return Exam{}, ErrJoinCodeUnavailable
	})
	if err == nil {
		if !override {
			_ = store.pool.QueryRow(ctx, `SELECT COALESCE(description,'') FROM quizzes WHERE id=$1`, quizID).Scan(&description)
		}
		_, err = store.pool.Exec(ctx, `UPDATE sessions SET description=NULLIF($1,'') WHERE id=$2`, service.NormalizeDescription(description), result.ID)
		result.Description = service.NormalizeDescription(description)
	}
	return result, err
}

func (store *Quizzes) Exams(ctx context.Context, owner QuizOwner, quizID int64) ([]Exam, error) {
	return withQuiz(ctx, store, owner, quizID, readQuiz, func(queries *db.Queries, _ db.Quiz) ([]Exam, error) {
		rows, err := queries.ListExams(ctx, quizID)
		if err != nil {
			return nil, err
		}
		stats, err := queries.ExamHistoryStats(ctx, quizID)
		if err != nil {
			return nil, err
		}
		byID := make(map[int64]db.ExamHistoryStatsRow, len(stats))
		for _, stat := range stats {
			byID[stat.ID] = stat
		}
		exams := make([]Exam, 0, len(rows))
		now := store.now()
		for _, row := range rows {
			exam := examView(row, now)
			if row.ReleasedAt.Valid {
				exam.Phase = service.ResultsReleased
			}
			stat := byID[row.ID]
			exam.ParticipantCount = stat.ParticipantCount
			if stat.AveragePercent >= 0 {
				exam.AveragePercent = &stat.AveragePercent
			}
			exams = append(exams, exam)
		}
		return exams, err
	})
}

func (store *Quizzes) Exam(ctx context.Context, owner QuizOwner, quizID, examID int64, closeEarly bool) (Exam, error) {
	access := readQuiz
	if closeEarly {
		access = writeQuiz
	}
	result, err := withQuiz(ctx, store, owner, quizID, access, func(queries *db.Queries, _ db.Quiz) (Exam, error) {
		var row db.Session
		var err error
		if closeEarly {
			row, err = queries.CloseExam(ctx, db.CloseExamParams{QuizID: quizID, ID: examID, ClosedAt: timestamp(store.now())})
		} else {
			row, err = queries.GetExam(ctx, db.GetExamParams{QuizID: quizID, ID: examID})
		}
		return examView(row, store.now()), err
	})
	if err == nil {
		var released *time.Time
		_ = store.pool.QueryRow(ctx, `SELECT released_at FROM sessions WHERE id=$1`, examID).Scan(&released)
		if released != nil {
			result.Phase = service.ResultsReleased
		}
		if closeEarly {
			store.Events.Publish(examID, service.ExamEvent{Kind: "phase_changed"})
		}
	}
	return result, err
}

func (store *Quizzes) Resolve(ctx context.Context, code string) (ResolvedExam, error) {
	if !service.ValidJoinCode(code) {
		return ResolvedExam{}, nil
	}
	row, err := store.queries.ResolveExam(ctx, code)
	now := store.now()
	if errors.Is(err, pgx.ErrNoRows) || (row.ExpiresAt.Valid && !now.Before(row.ExpiresAt.Time)) {
		return ResolvedExam{}, nil
	}
	if err != nil {
		return ResolvedExam{}, err
	}
	times := service.ExamTimes{StartsAt: row.StartsAt.Time, EntryEndsAt: row.EntryEndsAt.Time}
	return ResolvedExam{Exists: true, Joinable: times.Joinable(now), Title: row.QuizTitle}, nil
}
