package httpapi

import (
	"bytes"
	"mime"
	"net/http"
	"quickquiz/internal/service"
	"quickquiz/internal/store"
)

func (api *quizAPI) classAnalytics(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, classID int64) {
	if !accountRequired(w, owner) {
		return
	}
	class, result, err := api.store.ClassAnalytics(r.Context(), owner.AccountID.Int64, classID)
	api.respond(w, r, 200, struct {
		Class store.Class `json:"class"`
		service.ClassAnalytics
	}{class, result}, err)
}

func (api *quizAPI) classRosterCSV(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, classID int64) {
	if !accountRequired(w, owner) {
		return
	}
	class, result, err := api.store.ClassAnalytics(r.Context(), owner.AccountID.Int64, classID)
	if err != nil {
		api.respond(w, r, 200, nil, err)
		return
	}
	var buffer bytes.Buffer
	if err := service.WriteClassRosterCSV(&buffer, result.Students); err != nil {
		api.respond(w, r, 200, nil, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": service.CSVFilename(class.Name+"-roster", api.now())}))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = buffer.WriteTo(w)
}
