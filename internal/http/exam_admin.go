package httpapi

import (
	"bytes"
	"mime"
	"net/http"
	"quickquiz/internal/service"
	"quickquiz/internal/store"
)

func (api *quizAPI) removeParticipant(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, examID int64) {
	participantID, ok := routeID(r, "participant")
	if !ok || participantID == 0 {
		problem(w, 404, "not_found")
		return
	}
	api.respond(w, r, http.StatusNoContent, nil, api.store.RemoveParticipant(r.Context(), owner, examID, participantID))
}

func (api *quizAPI) deleteExam(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, examID int64) {
	api.respond(w, r, http.StatusNoContent, nil, api.store.DeleteExam(r.Context(), owner, examID))
}

func (api *quizAPI) analytics(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, examID int64) {
	result, err := api.store.Analytics(r.Context(), owner, examID)
	api.respond(w, r, http.StatusOK, result, err)
}

func (api *quizAPI) exportCSV(w http.ResponseWriter, r *http.Request, owner store.QuizOwner, _, examID int64) {
	exam, participants, err := api.store.ExportExam(r.Context(), owner, examID)
	if err != nil {
		api.respond(w, r, http.StatusOK, nil, err)
		return
	}
	var buffer bytes.Buffer
	if err := service.WriteCSV(&buffer, participants); err != nil {
		api.respond(w, r, http.StatusOK, nil, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": service.CSVFilename(exam.Title, exam.StartsAt)}))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = buffer.WriteTo(w)
}
