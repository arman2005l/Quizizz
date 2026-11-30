package httpapi

import (
	"github.com/jackc/pgx/v5/pgtype"
	"net/http"
	"quickquiz/internal/store"
	"strings"
)

func accountRequired(w http.ResponseWriter, owner store.QuizOwner) bool {
	if owner.AccountID.Valid {
		return true
	}
	problem(w, http.StatusForbidden, "account_required")
	return false
}

func (api *quizAPI) classes(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, id int64) {
	if !accountRequired(w, owner) {
		return
	}
	ctx := r.Context()
	uid := owner.AccountID.Int64
	if r.Method == http.MethodGet {
		data, err := api.store.Classes(ctx, uid)
		api.respond(w, r, http.StatusOK, data, err)
		return
	}
	if r.Method == http.MethodDelete {
		if r.URL.Query().Get("confirm") != "true" {
			problem(w, http.StatusBadRequest, "confirmation_required")
			return
		}
		api.respond(w, r, http.StatusNoContent, nil, api.store.DeleteClass(ctx, uid, id))
		return
	}
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !readBody(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || len([]rune(body.Name)) > 160 || len([]rune(body.Description)) > 2000 {
		problem(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if r.Method == http.MethodPost {
		data, err := api.store.CreateClass(ctx, uid, body.Name, body.Description)
		api.respond(w, r, http.StatusCreated, data, err)
	} else {
		data, err := api.store.RenameClass(ctx, uid, id, body.Name)
		api.respond(w, r, http.StatusOK, data, err)
	}
}

func (api *quizAPI) moveQuiz(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, id, _ int64) {
	if !accountRequired(w, owner) {
		return
	}
	var body struct {
		ClassID *int64 `json:"class_id"`
	}
	if !readBody(w, r, &body) {
		return
	}
	class := pgtype.Int8{}
	if body.ClassID != nil {
		if *body.ClassID <= 0 {
			problem(w, http.StatusBadRequest, "invalid_request")
			return
		}
		class = pgtype.Int8{Int64: *body.ClassID, Valid: true}
	}
	api.respond(w, r, http.StatusNoContent, nil, api.store.MoveQuiz(r.Context(), owner.AccountID, id, class))
}
