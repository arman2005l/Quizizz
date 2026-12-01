package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"quickquiz/internal/service"
	"quickquiz/internal/store"
)

type quizAPI struct {
	auth         *Auth
	store        *store.Quizzes
	limiter      resolveLimiter
	now          func() time.Time
	students     *store.StudentStore
	studentLimit studentRateLimiter
}

func newQuizAPI(auth *Auth, quizzes *store.Quizzes) *quizAPI {
	return &quizAPI{auth: auth, store: quizzes, now: time.Now, students: quizzes.Students(), limiter: resolveLimiter{perPeer: auth.rates.Resolve, maximum: auth.rates.ResolveTotal}}
}

type quizHandler func(http.ResponseWriter, *http.Request, store.QuizOwner, int64, int64)

func (api *quizAPI) register(mux *http.ServeMux) {
	const quizzes = "/api/quizzes"
	const quiz = quizzes + "/{quiz}"
	const questions = quiz + "/questions"
	const exams = quiz + "/exams"
	for pattern, handler := range map[string]quizHandler{
		"GET /api/teacher/classes/{item}/analytics":                        api.classAnalytics,
		"GET /api/teacher/classes/{item}/export.csv":                       api.classRosterCSV,
		"GET /api/classes":                                                 api.classes,
		"POST /api/classes":                                                api.classes,
		"PUT /api/classes/{item}":                                          api.classes,
		"DELETE /api/classes/{item}":                                       api.classes,
		"PUT " + quiz + "/class":                                           api.moveQuiz,
		"POST /api/teacher/exams/{item}/participants/{participant}/remove": api.removeParticipant,
		"DELETE /api/teacher/exams/{item}":                                 api.deleteExam,
		"GET /api/teacher/exams/{item}/analytics":                          api.analytics,
		"GET /api/teacher/exams/{item}/export.csv":                         api.exportCSV,
		"GET " + quizzes:                                                   api.listQuizzes,
		"POST " + quizzes:                                                  api.saveQuiz,
		"GET " + quiz:                                                      api.getQuiz,
		"PUT " + quiz:                                                      api.saveQuiz,
		"DELETE " + quiz:                                                   api.deleteQuiz,
		"POST " + quiz + "/duplicate":                                      api.duplicate,
		"POST " + questions:                                                api.saveQuestion,
		"PUT " + questions + "/{item}":                                     api.saveQuestion,
		"DELETE " + questions + "/{item}":                                  api.deleteQuestion,
		"PUT " + questions + "/reorder":                                    api.reorder,
		"POST " + quiz + "/start-exam":                                     api.start,
		"GET " + exams:                                                     api.listExams,
		"GET " + exams + "/{item}":                                         api.exam,
		"POST " + exams + "/{item}/close":                                  api.exam,
		"POST " + exams + "/{item}/release":                                api.release,
		"GET " + exams + "/{item}/participants":                            api.participants,
		"GET /api/teacher/exams/{item}/events":                             api.events,
		"GET /api/teacher/exams/{item}/snapshot":                           api.snapshot,
	} {
		mux.Handle(pattern, api.auth.WithCurrentOwner(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			owner := CurrentOwner(r.Context())
			id := pgtype.Int8{Int64: owner.ID, Valid: owner.ID > 0}
			scope := store.QuizOwner{}
			switch owner.Kind {
			case Teacher:
				scope.AccountID = id
			case Instant:
				scope.InstantID = id
			default:
				problem(w, http.StatusUnauthorized, "owner_required")
				return
			}
			quizID, quizOK := routeID(r, "quiz")
			itemID, itemOK := routeID(r, "item")
			if !quizOK || !itemOK {
				problem(w, http.StatusNotFound, "not_found")
				return
			}
			handler(w, r, scope, quizID, itemID)
		})))
	}
	mux.HandleFunc("GET /api/join/{code}", api.resolve)
	mux.HandleFunc("POST /api/exams/{code}/link", api.linkAttempt)
	mux.HandleFunc("GET /api/student/results", api.savedResults)
	mux.HandleFunc("GET /api/student/results/{item}", api.savedResults)
	mux.HandleFunc("DELETE /api/student/results/{item}", api.savedResults)
	mux.HandleFunc("DELETE /api/student/account", api.deleteStudentAccount)
	mux.HandleFunc("POST /api/exams/{code}/join", api.join)
	mux.HandleFunc("GET /api/exams/{code}/state", api.studentState)
	mux.HandleFunc("POST /api/exams/{code}/start", api.studentStart)
	mux.HandleFunc("POST /api/exams/{code}/answers", api.studentAnswer)
	mux.HandleFunc("POST /api/exams/{code}/submit", api.studentSubmit)
	mux.HandleFunc("GET /api/exams/{code}/results", api.studentResults)
}

func routeID(r *http.Request, name string) (int64, bool) {
	value := r.PathValue(name)
	if value == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}

func readBody(w http.ResponseWriter, r *http.Request, target any) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		problem(w, http.StatusUnsupportedMediaType, "invalid_request")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		problem(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func (api *quizAPI) respond(w http.ResponseWriter, r *http.Request, status int, data any, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		problem(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrParticipantRemoved):
		problem(w, http.StatusGone, "participant_removed")
	case errors.Is(err, store.ErrParticipantFinalized):
		problem(w, http.StatusConflict, "participant_finalized")
	case errors.Is(err, store.ErrExamReleased):
		problem(w, http.StatusConflict, "results_released")
	case errors.Is(err, store.ErrQuizLocked):
		problem(w, http.StatusConflict, "quiz_locked")
	case errors.Is(err, store.ErrQuestionLimit):
		problem(w, http.StatusConflict, "question_limit")
	case errors.Is(err, store.ErrInvalidOrder):
		problem(w, http.StatusBadRequest, "invalid_question_order")
	case errors.Is(err, store.ErrEmptyQuiz):
		problem(w, http.StatusConflict, "empty_quiz")
	case errors.Is(err, store.ErrJoinCodeUnavailable):
		w.Header().Set("Retry-After", "1")
		problem(w, http.StatusServiceUnavailable, "try_again")
	case err != nil:
		api.auth.internalError(w, r, err)
	case status == http.StatusNoContent:
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
	default:
		writeJSON(w, status, data)
	}
}

func (api *quizAPI) listQuizzes(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, _ int64) {
	filter := r.URL.Query().Get("class")
	if filter != "" && !accountRequired(w, owner) {
		return
	}
	data, err := api.store.List(r.Context(), owner)
	if err == nil && filter != "" && filter != "all" {
		var id int64
		if filter != "unassigned" {
			var parseErr error
			id, parseErr = strconv.ParseInt(filter, 10, 64)
			if parseErr != nil || id <= 0 {
				problem(w, http.StatusBadRequest, "invalid_request")
				return
			}
			classes, classErr := api.store.Classes(r.Context(), owner.AccountID.Int64)
			if classErr != nil {
				api.respond(w, r, http.StatusOK, nil, classErr)
				return
			}
			found := false
			for _, class := range classes {
				if class.ID == id {
					found = true
				}
			}
			if !found {
				problem(w, http.StatusNotFound, "not_found")
				return
			}
		}
		filtered := make([]store.Quiz, 0)
		for _, quiz := range data {
			if (filter == "unassigned" && quiz.ClassID == nil) || (quiz.ClassID != nil && *quiz.ClassID == id) {
				filtered = append(filtered, quiz)
			}
		}
		data = filtered
	}
	api.respond(w, r, http.StatusOK, data, err)
}

func (api *quizAPI) saveQuiz(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, _ int64) {
	var input service.QuizInput
	if quizID == 0 {
		input = service.DefaultQuiz()
	}
	if !readBody(w, r, &input) {
		return
	}
	if !input.Validate() {
		problem(w, http.StatusBadRequest, "invalid_quiz")
		return
	}
	if quizID == 0 {
		data, err := api.store.Create(r.Context(), owner, input)
		api.respond(w, r, http.StatusCreated, data, err)
		return
	}
	data, err := api.store.Update(r.Context(), owner, quizID, input)
	api.respond(w, r, http.StatusOK, data, err)
}

func (api *quizAPI) getQuiz(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, _ int64) {
	data, err := api.store.Get(r.Context(), owner, quizID)
	api.respond(w, r, http.StatusOK, data, err)
}

func (api *quizAPI) deleteQuiz(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, _ int64) {
	api.respond(w, r, http.StatusNoContent, nil, api.store.Delete(r.Context(), owner, quizID))
}

func (api *quizAPI) duplicate(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, _ int64) {
	data, err := api.store.Duplicate(r.Context(), owner, quizID)
	api.respond(w, r, http.StatusCreated, data, err)
}

func (api *quizAPI) saveQuestion(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, questionID int64) {
	input := service.QuestionInput{Points: 1}
	if !readBody(w, r, &input) {
		return
	}
	if !input.Validate() {
		problem(w, http.StatusBadRequest, "invalid_question")
		return
	}
	status := http.StatusOK
	if questionID == 0 {
		status = http.StatusCreated
	}
	data, err := api.store.SaveQuestion(r.Context(), owner, quizID, questionID, input)
	api.respond(w, r, status, data, err)
}

func (api *quizAPI) deleteQuestion(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, questionID int64) {
	api.respond(w, r, http.StatusNoContent, nil, api.store.DeleteQuestion(r.Context(), owner, quizID, questionID))
}

func (api *quizAPI) reorder(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, _ int64) {
	var input struct {
		QuestionIDs []int64 `json:"question_ids"`
	}
	if !readBody(w, r, &input) {
		return
	}
	if input.QuestionIDs == nil || len(input.QuestionIDs) > service.MaxQuestions {
		problem(w, http.StatusBadRequest, "invalid_question_order")
		return
	}
	api.respond(w, r, http.StatusNoContent, nil, api.store.Reorder(r.Context(), owner, quizID, input.QuestionIDs))
}

func (api *quizAPI) start(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, _ int64) {
	var input struct {
		Description string `json:"description"`
	}
	hasOverride := r.ContentLength != 0
	if hasOverride && !readBody(w, r, &input) {
		return
	}
	input.Description = service.NormalizeDescription(input.Description)
	if len([]rune(input.Description)) > service.MaxDescription {
		problem(w, http.StatusBadRequest, "description_too_long")
		return
	}
	var data store.Exam
	var err error
	if hasOverride {
		data, err = api.store.StartOverride(r.Context(), owner, quizID, input.Description)
	} else {
		data, err = api.store.Start(r.Context(), owner, quizID)
	}
	api.respond(w, r, http.StatusCreated, data, err)
}

func (api *quizAPI) listExams(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, _ int64) {
	data, err := api.store.Exams(r.Context(), owner, quizID)
	api.respond(w, r, http.StatusOK, data, err)
}

func (api *quizAPI) exam(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, examID int64) {
	data, err := api.store.Exam(r.Context(), owner, quizID, examID, r.Method == http.MethodPost)
	api.respond(w, r, http.StatusOK, data, err)
}
func (api *quizAPI) release(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, examID int64) {
	api.respond(w, r, http.StatusNoContent, nil, api.store.ReleaseResults(r.Context(), owner, quizID, examID))
}

func (api *quizAPI) participants(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, quizID, examID int64) {
	data, err := api.store.ParticipantReport(r.Context(), owner, quizID, examID)
	api.respond(w, r, http.StatusOK, data, err)
}

func (api *quizAPI) resolve(w http.ResponseWriter, r *http.Request) {
	peer := clientKey(r)
	if !api.limiter.allow(peer, api.now()) {
		w.Header().Set("Retry-After", "60")
		problem(w, http.StatusTooManyRequests, "try_again")
		return
	}
	data, resolveErr := api.store.Resolve(r.Context(), strings.ToUpper(r.PathValue("code")))
	api.respond(w, r, http.StatusOK, data, resolveErr)
}

type resolveLimiter struct {
	perPeer, maximum int
	mu               sync.Mutex
	window           int64
	peers            map[string]int
	total            int
}

func (limit *resolveLimiter) allow(peer string, now time.Time) bool {
	limit.mu.Lock()
	defer limit.mu.Unlock()
	minute := now.Unix() / 60
	if limit.peers == nil || minute != limit.window {
		limit.window, limit.total, limit.peers = minute, 0, make(map[string]int)
	}
	perPeer, maximum := limit.perPeer, limit.maximum
	if perPeer == 0 {
		perPeer = 120
	}
	if maximum == 0 {
		maximum = 1800
	}
	if limit.total >= maximum || limit.peers[peer] >= perPeer {
		return false
	}
	limit.total++
	limit.peers[peer]++
	return true
}
