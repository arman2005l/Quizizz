package httpapi

import (
	"bytes"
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

func TestClassAnalyticsRoutes(t *testing.T) {
	ctx := context.Background()
	pool := testQuizPool(t)
	authStore := store.NewAuth(pool)
	handler := NewAuth(authStore, slog.New(slog.NewTextHandler(io.Discard, nil)), false, time.Hour, time.Hour).Routes(store.NewQuizzes(pool))
	ownerCookie := func(letter string, instant bool) *http.Cookie {
		t.Helper()
		token := []byte(strings.Repeat(letter, 32))
		name := teacherCookie
		var err error
		if instant {
			name = instantCookie
			err = authStore.NewTempOwner(ctx, token, time.Now().Add(time.Hour))
		} else {
			err = authStore.Register(ctx, letter+"@test.example", "unused", token, time.Now().Add(time.Hour))
		}
		if err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: name, Value: base64.RawURLEncoding.EncodeToString(token)}
	}
	owner, other, instant := ownerCookie("a", false), ownerCookie("b", false), ownerCookie("c", true)
	call := func(method, path, body string, cookie *http.Cookie, want int, out any) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, res.Code, want, res.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(res.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		return res
	}
	var class store.Class
	call("POST", "/classes", `{"name":"Math"}`, owner, 201, &class)
	endpoint := fmt.Sprintf("/teacher/classes/%d", class.ID)
	var result service.ClassAnalytics
	call("GET", endpoint+"/analytics", "", owner, 200, &result)
	if result.ExamsHeld != 0 || result.Students == nil || result.Questions == nil {
		t.Fatal(result)
	}
	call("GET", endpoint+"/analytics", "", other, 404, nil)
	call("GET", endpoint+"/analytics", "", instant, 403, nil)
	call("GET", endpoint+"/analytics", "", nil, 401, nil)
	call("GET", endpoint+"/export.csv", "", other, 404, nil)
	var quiz store.Quiz
	call("POST", "/quizzes", `{"title":"Numbers"}`, owner, 201, &quiz)
	quizPath := fmt.Sprintf("/quizzes/%d", quiz.ID)
	call("PUT", quizPath+"/class", fmt.Sprintf(`{"class_id":%d}`, class.ID), owner, 204, nil)
	var question store.Question
	call("POST", quizPath+"/questions", `{"kind":"single_choice","prompt":"Question","options":["A","B"],"correct_index":0,"points":2}`, owner, 201, &question)
	var first, second store.Exam
	call("POST", quizPath+"/start-exam", "", owner, 201, &first)
	call("POST", quizPath+"/start-exam", "", owner, 201, &second)
	var participantID int64
	if err := pool.QueryRow(ctx, `INSERT INTO participants(session_id,first_name,last_name,normalized_name,token_hash,shuffle_seed,status,score,max_score) VALUES ($1,'=First','Student','=first student',decode(repeat('ab',32),'hex'),1,'submitted',2,2) RETURNING id`, first.ID).Scan(&participantID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO answers(participant_id,question_id,response,is_correct,answered_at) VALUES($1,$2,'{}',true,now())`, participantID, question.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO participants(session_id,first_name,last_name,normalized_name,token_hash,shuffle_seed,status) VALUES ($1,'Pending','Student','pending student',decode(repeat('cd',32),'hex'),1,'in_progress')`, second.ID); err != nil {
		t.Fatal(err)
	}
	call("GET", endpoint+"/analytics", "", owner, 200, &result)
	if result.ExamsHeld != 2 || len(result.Students) != 1 || result.Students[0].ExamsMissed != 1 || result.OverallAverage != 100 || len(result.Questions) != 1 || result.Questions[0].CorrectPercent != 100 {
		t.Fatalf("unexpected: %+v", result)
	}
	csv := call("GET", endpoint+"/export.csv", "", owner, 200, nil)
	if !bytes.HasPrefix(csv.Body.Bytes(), []byte{0xef, 0xbb, 0xbf}) || !strings.Contains(csv.Body.String(), "'=First Student") || !strings.HasPrefix(csv.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("bad CSV: %s", csv.Body.String())
	}
}
