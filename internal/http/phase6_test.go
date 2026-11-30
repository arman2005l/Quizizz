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

	"quickquiz/internal/store"
)

func TestClassesAndClaim(t *testing.T) {
	ctx := context.Background()
	pool := testQuizPool(t)
	authStore := store.NewAuth(pool)
	handler := NewAuth(authStore, slog.New(slog.NewTextHandler(io.Discard, nil)), false, time.Hour, time.Hour).Routes(store.NewQuizzes(pool))
	call := func(method, path, body string, cookie *http.Cookie, status int, out any) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, response.Code, status, response.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		return response
	}
	cookieFrom := func(response *httptest.ResponseRecorder, name string) *http.Cookie {
		t.Helper()
		for _, cookie := range response.Result().Cookies() {
			if cookie.Name == name && cookie.MaxAge >= 0 {
				return cookie
			}
		}
		t.Fatalf("missing cookie %s", name)
		return nil
	}
	instant := cookieFrom(call("POST", "/auth/instant", "", nil, 201, nil), instantCookie)
	other := cookieFrom(call("POST", "/auth/instant", "", nil, 201, nil), instantCookie)
	var quiz, unrelated store.Quiz
	call("POST", "/quizzes", `{"title":"Instant quiz"}`, instant, 201, &quiz)
	call("POST", "/quizzes", `{"title":"Other quiz"}`, other, 201, &unrelated)
	path := fmt.Sprintf("/quizzes/%d", quiz.ID)
	call("POST", path+"/questions", `{"kind":"single_choice","prompt":"Question","options":["A","B"],"correct_index":0,"points":2}`, instant, 201, nil)
	var exam store.Exam
	call("POST", path+"/start-exam", "", instant, 201, &exam)
	var history []store.Exam
	call("GET", path+"/exams", "", instant, 200, &history)
	if len(history) != 1 || history[0].ParticipantCount != 0 || history[0].AveragePercent != nil {
		t.Fatalf("empty history: %+v", history)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO participants (session_id,first_name,last_name,normalized_name,token_hash,shuffle_seed,status,score,max_score) VALUES ($1,'Test','Student','test student',decode(repeat('ab',32),'hex'),1,'submitted',1,2)`, exam.ID); err != nil {
		t.Fatal(err)
	}
	var problemBody map[string]string
	call("GET", "/classes", "", instant, 403, &problemBody)
	if problemBody["error"] != "account_required" {
		t.Fatal(problemBody)
	}
	const credentials = `{"email":"claim@example.test","password":"long-password-123"}`
	account := cookieFrom(call("POST", "/auth/register", credentials, nil, 201, nil), teacherCookie)
	var existing store.Quiz
	call("POST", "/quizzes", `{"title":"Existing quiz"}`, account, 201, &existing)
	claim := strings.TrimSuffix(credentials, "}") + `,"save_current_work":true}`
	call("POST", "/auth/login", claim, nil, 409, nil)
	response := call("POST", "/auth/login", claim, instant, 200, nil)
	account = cookieFrom(response, teacherCookie)
	var oldToken []byte
	oldToken, _ = base64.RawURLEncoding.DecodeString(instant.Value)
	if _, err := authStore.TempOwner(ctx, oldToken); err != store.ErrNotFound {
		t.Fatalf("old token: %v", err)
	}
	call("POST", "/auth/login", claim, instant, 409, nil)
	call("GET", path, "", instant, 401, nil)
	call("GET", fmt.Sprintf("/quizzes/%d", unrelated.ID), "", account, 404, nil)
	var quizzes []store.Quiz
	call("GET", "/quizzes", "", account, 200, &quizzes)
	if len(quizzes) != 2 {
		t.Fatalf("account quizzes: %+v", quizzes)
	}
	var expiring int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM quizzes WHERE id=$1 AND (expires_at IS NOT NULL OR temp_owner_id IS NOT NULL)) + (SELECT count(*) FROM sessions WHERE quiz_id=$1 AND expires_at IS NOT NULL)`, quiz.ID).Scan(&expiring); err != nil || expiring != 0 {
		t.Fatalf("expiring rows %d: %v", expiring, err)
	}
	expired := cookieFrom(call("POST", "/auth/instant", "", nil, 201, nil), instantCookie)
	var expiredQuiz store.Quiz
	call("POST", "/quizzes", `{"title":"Expiring quiz"}`, expired, 201, &expiredQuiz)
	if _, err := pool.Exec(ctx, `UPDATE quizzes SET expires_at=now()-interval '1 second' WHERE id=$1`, expiredQuiz.ID); err != nil {
		t.Fatal(err)
	}
	if err := authStore.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	var deleted bool
	if err := pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM quizzes WHERE id=$1)`, expiredQuiz.ID).Scan(&deleted); err != nil || !deleted {
		t.Fatalf("cleanup did not delete expired quiz: %v", err)
	}
	call("GET", path, "", account, 200, nil)
	call("GET", path+"/exams", "", account, 200, &history)
	if len(history) != 1 || history[0].ID != exam.ID || history[0].ParticipantCount != 1 || history[0].AveragePercent == nil || *history[0].AveragePercent != 50 {
		t.Fatalf("history: %+v", history)
	}
	var class store.Class
	call("POST", "/classes", `{"name":"Math","description":"Optional text"}`, account, 201, &class)
	classPath := fmt.Sprintf("/classes/%d", class.ID)
	call("PUT", classPath, `{"name":"Science"}`, account, 200, &class)
	if class.Name != "Science" || class.Description != "Optional text" {
		t.Fatal(class)
	}
	call("PUT", path+"/class", fmt.Sprintf(`{"class_id":%d}`, class.ID), account, 204, nil)
	call("GET", fmt.Sprintf("/quizzes?class=%d", class.ID), "", account, 200, &quizzes)
	if len(quizzes) != 1 || quizzes[0].ID != quiz.ID {
		t.Fatal(quizzes)
	}
	call("PUT", path+"/class", `{"class_id":null}`, account, 204, nil)
	call("GET", fmt.Sprintf("/quizzes?class=%d", class.ID), "", account, 200, &quizzes)
	if len(quizzes) != 0 {
		t.Fatal(quizzes)
	}
	call("PUT", path+"/class", fmt.Sprintf(`{"class_id":%d}`, class.ID), account, 204, nil)
	call("DELETE", classPath, "", account, 400, nil)
	call("DELETE", classPath+"?confirm=true", "", account, 204, nil)
	call("GET", "/quizzes?class=unassigned", "", account, 200, &quizzes)
	if len(quizzes) != 2 {
		t.Fatal(quizzes)
	}
	call("GET", path+"/exams", "", account, 200, &history)
	// Register into a fresh account, then verify the independent workspace is saved there.
	var separate = `{"email":"separate@example.test","password":"long-password-456","save_current_work":true}`
	otherAccount := cookieFrom(call("POST", "/auth/register", separate, other, 201, nil), teacherCookie)
	call("GET", fmt.Sprintf("/quizzes/%d", unrelated.ID), "", otherAccount, 200, nil)
	call("GET", path, "", otherAccount, 404, nil)
	var foreignClass store.Class
	call("POST", "/classes", `{"name":"Foreign class"}`, otherAccount, 201, &foreignClass)
	foreignPath := fmt.Sprintf("/classes/%d", foreignClass.ID)
	call("PUT", foreignPath, `{"name":"Unauthorized"}`, account, 404, nil)
	call("DELETE", foreignPath+"?confirm=true", "", account, 404, nil)
	call("PUT", path+"/class", fmt.Sprintf(`{"class_id":%d}`, foreignClass.ID), account, 404, nil)
	call("GET", fmt.Sprintf("/quizzes?class=%d", foreignClass.ID), "", account, 404, nil)
}
