package httpapi

import (
	"context"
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

func TestStudentAccounts(t *testing.T) {
	ctx := context.Background()
	pool := testQuizPool(t)
	authStore := store.NewAuth(pool)
	quizzes := store.NewQuizzes(pool)
	handler := NewAuth(authStore, slog.New(slog.NewTextHandler(io.Discard, nil)), false, time.Hour, time.Hour).Routes(quizzes)
	call := func(method, path, body string, want int, out any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, res.Code, want, res.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(res.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		return res
	}
	cookieFrom := func(res *httptest.ResponseRecorder, name string) *http.Cookie {
		t.Helper()
		for _, cookie := range res.Result().Cookies() {
			if cookie.Name == name && cookie.MaxAge >= 0 {
				return cookie
			}
		}
		t.Fatalf("missing cookie %s", name)
		return nil
	}
	const teacherCredentials = `{"email":"teacher@example.test","password":"long-password-123"}`
	const studentCredentials = `{"email":" STUDENT@example.test ","password":"long-password-123"}`
	const otherCredentials = `{"email":"other@example.test","password":"long-password-123"}`
	teacher := cookieFrom(call("POST", "/auth/register", teacherCredentials, 201, nil), teacherCookie)
	instant := cookieFrom(call("POST", "/auth/instant", "", 201, nil), instantCookie)
	other := cookieFrom(call("POST", "/student/auth/register", otherCredentials, 201, nil), studentAccountCookie)
	call("POST", "/student/auth/login", teacherCredentials, 401, nil)
	call("GET", "/student/results", "", 401, nil, teacher)
	call("GET", "/student/results", "", 401, nil, &http.Cookie{Name: studentAccountCookie, Value: teacher.Value})
	call("GET", "/quizzes", "", 401, nil, other)
	call("GET", "/quizzes", "", 401, nil, &http.Cookie{Name: teacherCookie, Value: other.Value})
	call("POST", "/auth/login", otherCredentials, 401, nil)
	var quiz store.Quiz
	call("POST", "/quizzes", `{"title":"Saved quiz"}`, 201, &quiz, instant)
	quizPath := fmt.Sprintf("/quizzes/%d", quiz.ID)
	var question store.Question
	call("POST", quizPath+"/questions", `{"kind":"single_choice","prompt":"Question?","options":["A","B"],"correct_index":0,"points":2}`, 201, &question, instant)
	var exam store.Exam
	call("POST", quizPath+"/start-exam", "", 201, &exam, instant)
	examPath := "/exams/" + exam.JoinCode
	participant := cookieFrom(call("POST", examPath+"/join", `{"first_name":"Student","last_name":"One"}`, 201, nil), studentCookie(exam.JoinCode))
	call("POST", examPath+"/start", "", 200, nil, participant)
	call("POST", examPath+"/answers", fmt.Sprintf(`{"question_id":%d,"option_id":"q%d-o0"}`, question.ID, question.ID), 204, nil, participant)
	call("POST", examPath+"/submit", "", 200, nil, participant)
	call("POST", examPath+"/link", "", 401, nil, other)
	linkCredentials := strings.TrimSuffix(studentCredentials, "}") + fmt.Sprintf(`,"link_code":"%s"}`, exam.JoinCode)
	student := cookieFrom(call("POST", "/student/auth/register", linkCredentials, 201, nil, participant), studentAccountCookie)
	call("POST", examPath+"/link", "", 204, nil, student, participant)
	call("POST", examPath+"/link", "", 409, nil, other, participant)
	call("POST", examPath+"/link", "", 401, nil, teacher, participant)
	var results []store.SavedResult
	call("GET", "/student/results", "", 200, &results, student)
	if len(results) != 0 {
		t.Fatal("snapshot before release", results)
	}
	call("GET", examPath+"/results", "", 409, nil, participant)
	late := cookieFrom(call("POST", examPath+"/join", `{"first_name":"Student","last_name":"Two"}`, 201, nil), studentCookie(exam.JoinCode))
	call("POST", fmt.Sprintf("%s/exams/%d/release", quizPath, exam.ID), "", 204, nil, instant)
	call("GET", "/student/results", "", 200, &results, student)
	if len(results) != 1 || results[0].Score != 2 || results[0].Percent != 100 || results[0].QuizTitle != "Saved quiz" {
		t.Fatalf("saved list: %+v", results)
	}
	resultPath := fmt.Sprintf("/student/results/%d", results[0].ID)
	var detail store.SavedResult
	call("GET", resultPath, "", 200, &detail, student)
	if len(detail.Questions) != 1 || detail.Questions[0].Chosen == nil || *detail.Questions[0].Chosen != detail.Questions[0].Correct || len(detail.Questions[0].Options) != 2 || detail.Questions[0].PointsEarned != 2 {
		t.Fatalf("review: %+v", detail)
	}
	call("GET", resultPath, "", 404, nil, other)
	call("DELETE", resultPath, "", 404, nil, other)
	call("POST", examPath+"/link", "", 204, nil, other, late)
	call("GET", "/student/results", "", 200, &results, other)
	if len(results) != 1 {
		t.Fatal("late link missing", results)
	}
	otherPath := fmt.Sprintf("/student/results/%d", results[0].ID)
	call("DELETE", otherPath, "", 204, nil, other)
	call("POST", examPath+"/link", "", 204, nil, other, late)
	call("GET", "/student/results", "", 200, &results, other)
	if len(results) != 0 {
		t.Fatal("deleted snapshot recreated")
	}
	call("DELETE", fmt.Sprintf("/teacher/exams/%d", exam.ID), "", 204, nil, instant)
	call("GET", resultPath, "", 200, &detail, student)
	call("POST", "/auth/instant/exit", "", 204, nil, instant)
	instant = cookieFrom(call("POST", "/auth/instant", "", 201, nil), instantCookie)
	var autoQuiz store.Quiz
	call("POST", "/quizzes", `{"title":"Automatic release"}`, 201, &autoQuiz, instant)
	autoPath := fmt.Sprintf("/quizzes/%d", autoQuiz.ID)
	call("POST", autoPath+"/questions", `{"kind":"single_choice","prompt":"Another question","options":["A","B"],"correct_index":1,"points":1}`, 201, nil, instant)
	var autoExam store.Exam
	call("POST", autoPath+"/start-exam", "", 201, &autoExam, instant)
	autoExamPath := "/exams/" + autoExam.JoinCode
	autoParticipant := cookieFrom(call("POST", autoExamPath+"/join", `{"first_name":"Auto","last_name":"Student"}`, 201, nil), studentCookie(autoExam.JoinCode))
	call("POST", autoExamPath+"/link", "", 204, nil, autoParticipant, student)
	unlinkParticipant := cookieFrom(call("POST", autoExamPath+"/join", `{"first_name":"Other","last_name":"Student"}`, 201, nil), studentCookie(autoExam.JoinCode))
	call("POST", autoExamPath+"/link", "", 204, nil, unlinkParticipant, other)
	call("DELETE", "/student/account", "", 204, nil, other)
	var unlinked bool
	if err := pool.QueryRow(ctx, `SELECT user_id IS NULL FROM participants WHERE session_id=$1 AND first_name='Other'`, autoExam.ID).Scan(&unlinked); err != nil || !unlinked {
		t.Fatalf("account not unlinked: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET starts_at=now()-interval '2 days',entry_ends_at=now()-interval '2 days' WHERE id=$1`, autoExam.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE quizzes SET expires_at=now()-interval '1 second' WHERE id=$1`, autoQuiz.ID); err != nil {
		t.Fatal(err)
	}
	if err := authStore.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	call("GET", "/student/results", "", 200, &results, student)
	if len(results) != 2 {
		t.Fatalf("automatic release snapshot missing: %+v", results)
	}
	var removed bool
	if err := pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM sessions WHERE id=$1)`, autoExam.ID).Scan(&removed); err != nil || !removed {
		t.Fatalf("expired exam not removed: %v", err)
	}
	call("GET", resultPath, "", 200, &detail, student)
	call("POST", "/student/auth/logout", "", 204, nil, student)
	call("GET", resultPath, "", 401, nil, student)
	student = cookieFrom(call("POST", "/student/auth/login", studentCredentials, 200, nil), studentAccountCookie)
	call("DELETE", "/student/account", "", 204, nil, student)
	call("GET", resultPath, "", 401, nil, student)
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM student_results`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("remaining snapshots %d %v", count, err)
	}
}
