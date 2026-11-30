package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"quickquiz/internal/auth"
	"quickquiz/internal/service"
	"quickquiz/internal/store"
)

type studentAuthStore interface {
	RegisterStudent(context.Context, string, string, []byte, time.Time, string, []byte) error
	StudentByEmail(context.Context, string) (int64, string, error)
	Student(context.Context, []byte) (int64, error)
	NewStudentSession(context.Context, int64, []byte, time.Time, string, []byte) error
	DeleteStudentSession(context.Context, []byte) error
}

func (a *Auth) studentCredentials(w http.ResponseWriter, r *http.Request, register bool, email, password string, token []byte, expiry time.Time, code string) {
	s, ok := a.store.(studentAuthStore)
	if !ok {
		a.internalError(w, r, errors.New("student auth unavailable"))
		return
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	var participant []byte
	if code != "" {
		if !service.ValidJoinCode(code) {
			problem(w, 400, "invalid_request")
			return
		}
		participant, ok = participantToken(r, code)
		if !ok {
			problem(w, 401, "participant_required")
			return
		}
	}
	var err error
	status := http.StatusOK
	if register {
		var hash string
		hash, err = auth.HashPassword(password)
		if err == nil {
			err = s.RegisterStudent(r.Context(), email, hash, token, expiry, code, participant)
		}
		status = http.StatusCreated
	} else {
		id, hash, lookupErr := s.StudentByEmail(r.Context(), email)
		if lookupErr != nil && !errors.Is(lookupErr, store.ErrNotFound) {
			a.internalError(w, r, lookupErr)
			return
		}
		missing := errors.Is(lookupErr, store.ErrNotFound)
		if missing {
			hash = "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		}
		if !auth.VerifyPassword(hash, password) || missing {
			problem(w, 401, "invalid_credentials")
			return
		}
		err = s.NewStudentSession(r.Context(), id, token, expiry, code, participant)
	}
	if err != nil {
		a.studentAccountError(w, r, err)
		return
	}
	a.setCookie(w, studentAccountCookie, token, expiry)
	writeJSON(w, status, map[string]string{"kind": "student"})
}
func (a *Auth) studentAccountError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrConflict):
		problem(w, 409, "email_in_use")
	case errors.Is(err, store.ErrAlreadyLinked):
		problem(w, 409, "attempt_already_linked")
	case errors.Is(err, store.ErrNotFound):
		problem(w, 404, "not_found")
	default:
		a.internalError(w, r, err)
	}
}
func (a *Auth) studentID(w http.ResponseWriter, r *http.Request, required bool) (int64, bool) {
	s, ok := a.store.(studentAuthStore)
	token := a.token(r, studentAccountCookie)
	if ok && token != nil {
		id, err := s.Student(r.Context(), token)
		if err == nil {
			return id, true
		}
		if !errors.Is(err, store.ErrNotFound) {
			a.internalError(w, r, err)
			return 0, false
		}
	}
	if required {
		problem(w, 401, "student_account_required")
		return 0, false
	}
	return 0, true
}
func (a *Auth) studentOwner(w http.ResponseWriter, r *http.Request) {
	id, ok := a.studentID(w, r, false)
	if !ok {
		return
	}
	kind := "anonymous"
	if id != 0 {
		kind = "student"
	}
	writeJSON(w, 200, map[string]string{"kind": kind})
}
func (a *Auth) studentLogout(w http.ResponseWriter, r *http.Request) {
	id, ok := a.studentID(w, r, true)
	if !ok || id == 0 {
		return
	}
	if err := a.store.(studentAuthStore).DeleteStudentSession(r.Context(), a.token(r, studentAccountCookie)); err != nil {
		a.internalError(w, r, err)
		return
	}
	a.setCookie(w, studentAccountCookie, nil, time.Time{})
	w.WriteHeader(204)
}
func (api *quizAPI) linkAttempt(w http.ResponseWriter, r *http.Request) {
	id, ok := api.auth.studentID(w, r, true)
	if !ok {
		return
	}
	code := strings.ToUpper(r.PathValue("code"))
	token, ok := participantToken(r, code)
	if !ok {
		problem(w, 401, "participant_required")
		return
	}
	if err := api.students.LinkAttempt(r.Context(), id, code, token); err != nil {
		api.auth.studentAccountError(w, r, err)
		return
	}
	w.WriteHeader(204)
}
func (api *quizAPI) savedResults(w http.ResponseWriter, r *http.Request) {
	user, ok := api.auth.studentID(w, r, true)
	if !ok {
		return
	}
	id, valid := routeID(r, "item")
	if !valid {
		problem(w, 404, "not_found")
		return
	}
	if id == 0 {
		data, err := api.students.ListResults(r.Context(), user)
		api.respond(w, r, 200, data, err)
		return
	}
	if r.Method == http.MethodDelete {
		api.respond(w, r, 204, nil, api.students.DeleteResult(r.Context(), user, id))
		return
	}
	data, err := api.students.GetResult(r.Context(), user, id)
	api.respond(w, r, 200, data, err)
}
func (api *quizAPI) deleteStudentAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := api.auth.studentID(w, r, true)
	if !ok {
		return
	}
	if err := api.students.DeleteAccount(r.Context(), id); err != nil {
		api.auth.studentAccountError(w, r, err)
		return
	}
	api.auth.setCookie(w, studentAccountCookie, nil, time.Time{})
	w.WriteHeader(204)
}
