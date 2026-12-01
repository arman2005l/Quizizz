package httpapi

import (
	"encoding/hex"
	"net"
	"net/http"
	"quickquiz/internal/service"
	"quickquiz/internal/store"
	"strings"
	"sync"
	"time"
)

type studentRateLimiter struct {
	mu     sync.Mutex
	minute int64
	counts map[string]int
}

func (l *studentRateLimiter) allow(key string, limit int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	m := now.Unix() / 60
	if l.counts == nil || m != l.minute {
		l.minute = m
		l.counts = map[string]int{}
	}
	if l.counts[key] >= limit {
		return false
	}
	l.counts[key]++
	return true
}
func clientKey(r *http.Request) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host
}

func studentCookie(code string) string { return "qq_student_" + strings.ToUpper(code) }
func (api *quizAPI) token(r *http.Request, code string) ([]byte, bool) {
	return participantToken(r, code)
}
func participantToken(r *http.Request, code string) ([]byte, bool) {
	c, e := r.Cookie(studentCookie(code))
	if e != nil {
		return nil, false
	}
	b, e := hex.DecodeString(c.Value)
	return b, e == nil && len(b) == 32
}
func (api *quizAPI) studentState(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(r.PathValue("code"))
	token, ok := api.token(r, code)
	if !ok {
		problem(w, 401, "participant_required")
		return
	}
	s, err := api.students.State(r.Context(), code, token)
	if err != nil {
		api.respond(w, r, 404, nil, err)
		return
	}
	phase := service.InProgress
	now := api.now()
	if now.Before(s.EntryEndsAt) {
		phase = service.Open
	}
	release := s.EntryEndsAt.Add(time.Duration(s.DurationSec) * time.Second)
	if s.ReleasedAt != nil {
		release = *s.ReleasedAt
	}
	if !now.Before(release) {
		phase = service.ResultsReleased
	} else if s.Deadline != nil && !now.Before(*s.Deadline) {
		phase = service.AwaitingResults
	}
	status := s.Status
	writeJSON(w, 200, map[string]any{"title": s.Title, "description": s.Description, "phase": phase, "server_time": now.UTC(), "status": status, "deadline": s.Deadline, "results_release_time": release, "allow_back": s.AllowBack, "question_count": api.questionCount(r, s), "duration_sec": s.DurationSec})
}
func (api *quizAPI) studentResults(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(r.PathValue("code"))
	token, ok := api.token(r, code)
	if !ok {
		problem(w, 401, "participant_required")
		return
	}
	state, err := api.students.StateRaw(r.Context(), code, token)
	if err != nil {
		problem(w, 410, "results_expired")
		return
	}
	result, err := api.students.Results(r.Context(), state)
	if err == store.ErrResultsNotReady {
		problem(w, 409, "results_not_ready")
		return
	}
	if err == store.ErrResultsExpired {
		problem(w, 410, "results_expired")
		return
	}
	if err != nil {
		api.auth.internalError(w, r, err)
		return
	}
	writeJSON(w, 200, result)
}
func (api *quizAPI) questionCount(r *http.Request, s store.StudentState) int {
	qs, _ := api.students.Questions(r.Context(), s)
	return len(qs)
}
func (api *quizAPI) join(w http.ResponseWriter, r *http.Request) {
	if !api.studentLimit.allow("join:"+clientKey(r), api.auth.rates.Join, api.now()) {
		problem(w, 429, "try_again")
		return
	}
	var in struct {
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		StudentID string `json:"student_id"`
	}
	if !readBody(w, r, &in) {
		return
	}
	code := strings.ToUpper(r.PathValue("code"))
	token, state, err := api.students.Join(r.Context(), code, in.FirstName, in.LastName, in.StudentID)
	if err != nil {
		switch err {
		case store.ErrNameTaken:
			problem(w, 409, "name_taken")
		case store.ErrStudentIDTaken:
			problem(w, 409, "student_id_taken")
		case store.ErrStudentIDRequired:
			problem(w, 400, "student_id_required")
		case store.ErrExamClosed:
			problem(w, 409, "exam_closed")
		default:
			api.auth.internalError(w, r, err)
		}
		return
	}
	http.SetCookie(w, &http.Cookie{Name: studentCookie(code), Value: store.TokenCookieValue(token), Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: api.auth.secure || r.TLS != nil, MaxAge: int(api.auth.participantTTL / time.Second)})
	writeJSON(w, 201, map[string]any{"title": state.Title, "server_time": api.now().UTC(), "allow_back": state.AllowBack, "require_student_id": state.RequireStudentID})
}
func (api *quizAPI) studentStart(w http.ResponseWriter, r *http.Request) {
	if !api.studentLimit.allow("start:"+clientKey(r), api.auth.rates.Start, api.now()) {
		problem(w, 429, "try_again")
		return
	}
	api.withStudent(w, r, func(s store.StudentState, code string) (any, error) {
		s, err := api.students.Start(r.Context(), s)
		if err != nil {
			return nil, err
		}
		qs, err := api.students.Questions(r.Context(), s)
		return map[string]any{"server_time": api.now().UTC(), "deadline": s.Deadline, "questions": qs}, err
	})
}
func (api *quizAPI) studentAnswer(w http.ResponseWriter, r *http.Request) {
	token, _ := api.token(r, strings.ToUpper(r.PathValue("code")))
	if !api.studentLimit.allow("answer:"+store.TokenCookieValue(token), api.auth.rates.Answer, api.now()) {
		problem(w, 429, "try_again")
		return
	}
	var in struct {
		QuestionID int64  `json:"question_id"`
		OptionID   string `json:"option_id"`
	}
	if !readBody(w, r, &in) {
		return
	}
	api.withStudent(w, r, func(s store.StudentState, code string) (any, error) {
		return nil, api.students.Answer(r.Context(), s, in.QuestionID, in.OptionID)
	})
}
func (api *quizAPI) studentSubmit(w http.ResponseWriter, r *http.Request) {
	api.withStudent(w, r, func(s store.StudentState, code string) (any, error) {
		s, err := api.students.Submit(r.Context(), s)
		return map[string]any{"server_time": api.now().UTC(), "submitted_at": s.SubmittedAt}, err
	})
}
func (api *quizAPI) withStudent(w http.ResponseWriter, r *http.Request, fn func(store.StudentState, string) (any, error)) {
	code := strings.ToUpper(r.PathValue("code"))
	token, ok := api.token(r, code)
	if !ok {
		problem(w, 401, "participant_required")
		return
	}
	s, err := api.students.State(r.Context(), code, token)
	if err != nil {
		api.respond(w, r, 404, nil, err)
		return
	}
	v, err := fn(s, code)
	if err != nil {
		code := "internal_error"
		status := 500
		switch err {
		case store.ErrNoAttempt:
			code = "attempt_not_started"
			status = 409
		case store.ErrAlreadySubmitted:
			code = "already_submitted"
			status = 409
		case store.ErrDeadline:
			code = "time_over"
			status = 409
		case store.ErrInvalidOption:
			code = "invalid_option"
			status = 400
		}
		problem(w, status, code)
		return
	}
	if v == nil {
		w.WriteHeader(204)
		return
	}
	writeJSON(w, 200, v)
}
