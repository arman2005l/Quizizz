package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"quickquiz/internal/service"
	"quickquiz/internal/store"
)

func TestExamAdministration(t *testing.T) {
	ctx := context.Background()
	pool := testQuizPool(t)
	auth := store.NewAuth(pool)
	quizzes := store.NewQuizzes(pool)
	handler := NewAuth(auth, slog.New(slog.NewTextHandler(io.Discard, nil)), false, time.Hour, time.Hour).Routes(quizzes)
	ownerCookie := func(letter string) *http.Cookie {
		token := []byte(strings.Repeat(letter, 32))
		if err := auth.NewTempOwner(ctx, token, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: instantCookie, Value: base64.RawURLEncoding.EncodeToString(token)}
	}
	owner, other := ownerCookie("a"), ownerCookie("b")
	call := func(method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, response.Code, want, response.Body.String())
		}
		return response
	}
	decode := func(response *httptest.ResponseRecorder, out any) {
		t.Helper()
		if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	var quiz store.Quiz
	decode(call("POST", "/quizzes", `{"title":"Class, exercise","entry_window_sec":120,"duration_sec":180}`, owner, 201), &quiz)
	quizPath := fmt.Sprintf("/quizzes/%d", quiz.ID)
	var question store.Question
	decode(call("POST", quizPath+"/questions", `{"kind":"single_choice","prompt":"First?","options":["A","B"],"correct_index":0,"points":2}`, owner, 201), &question)
	var exam store.Exam
	decode(call("POST", quizPath+"/start-exam", "", owner, 201), &exam)
	examPath := fmt.Sprintf("/teacher/exams/%d", exam.ID)
	studentPath := "/exams/" + exam.JoinCode
	students := quizzes.Students()
	token, participant, err := students.Join(ctx, exam.JoinCode, "=Name", "Last", "@id")
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: studentCookie(exam.JoinCode), Value: store.TokenCookieValue(token)}
	removePath := fmt.Sprintf("%s/participants/%d/remove", examPath, participant.ID)
	for _, route := range []struct{ method, path string }{{"POST", removePath}, {"GET", examPath + "/analytics"}, {"GET", examPath + "/export.csv"}, {"DELETE", examPath}} {
		call(route.method, route.path, "", nil, 401)
		call(route.method, route.path, "", other, 404)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO answers(participant_id,question_id,response,is_correct) VALUES($1,$2,'{}',false)`, participant.ID, question.ID); err != nil {
		t.Fatal(err)
	}
	updates, unsubscribe := quizzes.Events.Subscribe(exam.ID)
	defer unsubscribe()
	call("POST", removePath, "", owner, 204)
	select {
	case event := <-updates:
		if event.Kind != "participant_removed" || event.ParticipantID != participant.ID {
			t.Fatal(event)
		}
	default:
		t.Fatal("missing removed event")
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM answers WHERE participant_id=$1`, participant.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("answers: %d %v", count, err)
	}
	removed := call("GET", studentPath+"/state", "", cookie, 410)
	if !strings.Contains(removed.Body.String(), `"participant_removed"`) {
		t.Fatal(removed.Body.String())
	}
	_, replacement, err := students.Join(ctx, exam.JoinCode, "=Name", "Last", "@id")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE participants SET status='submitted',finalized_at=now(),score=2,max_score=2 WHERE id=$1`, replacement.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO answers(participant_id,question_id,response,is_correct) VALUES($1,$2,$3,true)`, replacement.ID, question.ID, fmt.Sprintf(`{"option_id":"q%d-o0"}`, question.ID)); err != nil {
		t.Fatal(err)
	}
	finalized := call("POST", fmt.Sprintf("%s/participants/%d/remove", examPath, replacement.ID), "", owner, 409)
	if !strings.Contains(finalized.Body.String(), `"participant_finalized"`) {
		t.Fatal(finalized.Body.String())
	}
	_, active, err := students.Join(ctx, exam.JoinCode, "New", "Student", "")
	if err != nil {
		t.Fatal(err)
	}
	var analytics service.Analytics
	decode(call("GET", examPath+"/analytics", "", owner, 200), &analytics)
	if analytics.Counts["submitted"] != 1 || analytics.Score.Average != 2 || analytics.Percent.Median != 100 || analytics.Distribution[9] != 1 || len(analytics.Questions) != 1 || analytics.Questions[0].CorrectPercent != 100 || analytics.Questions[0].Options[0].Count != 1 {
		t.Fatalf("analytics: %+v", analytics)
	}
	exported := call("GET", examPath+"/export.csv", "", owner, 200)
	if !strings.HasPrefix(exported.Body.String(), "\xef\xbb\xbf") || !strings.Contains(exported.Body.String(), "'=Name Last,'@id,submitted,2,2,100.00") || !strings.Contains(exported.Header().Get("Content-Disposition"), "Class__exercise-") {
		t.Fatalf("export: %s %v", exported.Body.String(), exported.Header())
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET released_at=now() WHERE id=$1`, exam.ID); err != nil {
		t.Fatal(err)
	}
	released := call("POST", fmt.Sprintf("%s/participants/%d/remove", examPath, active.ID), "", owner, 409)
	if !strings.Contains(released.Body.String(), `"results_released"`) {
		t.Fatal(released.Body.String())
	}
	call("DELETE", examPath, "", owner, 204)
	for _, table := range []string{"sessions", "participants", "answers", "removed_participants"} {
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s: %d %v", table, count, err)
		}
	}
	decode(call("POST", quizPath+"/start-exam", "", owner, 201), &exam)
	_, participant, err = students.Join(ctx, exam.JoinCode, "Exit", "Student", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO answers(participant_id,question_id,response,is_correct) VALUES($1,$2,'{}',false)`, participant.ID, question.ID); err != nil {
		t.Fatal(err)
	}
	call("POST", "/auth/instant/exit", "", owner, 204)
	for _, table := range []string{"quizzes", "questions", "sessions", "participants", "answers", "removed_participants"} {
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("exit %s: %d %v", table, count, err)
		}
	}
}
