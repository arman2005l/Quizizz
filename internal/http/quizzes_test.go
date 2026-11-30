package httpapi

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"quickquiz/internal/store"
)

func TestResolveRateLimit(t *testing.T) {
	handler := http.NewServeMux()
	api := newQuizAPI(testAuth(&memoryAuth{}), store.NewQuizzes(nil))
	now := time.Unix(180, 0)
	api.now = func() time.Time { return now }
	api.register(handler)
	for index := range 121 {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "/api/join/invalid", nil))
		if index < 120 && response.Code != http.StatusOK {
			t.Fatalf("resolve %d returned %d", index, response.Code)
		}
		if index == 120 && (response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "") {
			t.Fatalf("expected a throttled request, got %d", response.Code)
		}
	}
	now = now.Add(time.Minute)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/api/join/invalid", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("limit did not reset: %d", response.Code)
	}
}

func testQuizPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := fmt.Sprintf("phase2_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	files, err := filepath.Glob("../../migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("migration files: %v (%v)", files, err)
	}
	for _, file := range files {
		script, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(script), "-- +goose Down")
		if _, err := pool.Exec(ctx, up); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	return pool
}

func TestQuizRoutes(t *testing.T) {
	ctx := context.Background()
	pool := testQuizPool(t)
	authStore := store.NewAuth(pool)
	quizzes := store.NewQuizzes(pool)
	handler := NewAuth(authStore, slog.New(slog.NewTextHandler(io.Discard, nil)), false, time.Hour, time.Hour).
		Routes(quizzes)

	expiry := time.Now().Add(time.Hour)
	makeOwner := func(kind, token string) *http.Cookie {
		t.Helper()
		bytes := []byte(strings.Repeat(token, 32))
		if kind == teacherCookie {
			if err := authStore.Register(ctx, token+"@example.test", "unused", bytes, expiry); err != nil {
				t.Fatal(err)
			}
		} else if err := authStore.NewTempOwner(ctx, bytes, expiry); err != nil {
			t.Fatal(err)
		}
		return &http.Cookie{Name: kind, Value: base64.RawURLEncoding.EncodeToString(bytes)}
	}
	instant := makeOwner(instantCookie, "i")
	otherInstant := makeOwner(instantCookie, "b")
	teacher := makeOwner(teacherCookie, "t")
	otherTeacher := makeOwner(teacherCookie, "u")

	call := func(t *testing.T, method, path, body string, cookie *http.Cookie, status int, out any) {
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
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body.String())
		}
		switch want := out.(type) {
		case nil:
		case string:
			var data map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil || data["error"] != want {
				t.Fatalf("response = %s, want error %s (%v)", response.Body.String(), want, err)
			}
		default:
			if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}

	const instantInput = `{"title":"Class exercise","entry_window_sec":120,"duration_sec":180,"shuffle_questions":true,"shuffle_choices":true,"allow_back":false,"require_student_id":true}`
	const single = `{"kind":"single_choice","prompt":"A question","options":["A","B"],"correct_index":0,"points":2}`
	const binary = `{"kind":"true_false","prompt":"Another question","options":["true","false"],"correct_index":1}`
	var quiz, account store.Quiz
	call(t, "POST", "/quizzes", instantInput, instant, 201, &quiz)
	call(t, "POST", "/quizzes", `{"title":"Account quiz"}`, teacher, 201, &account)
	path := fmt.Sprintf("/quizzes/%d", quiz.ID)
	accountPath := fmt.Sprintf("/quizzes/%d", account.ID)
	call(t, "POST", path+"/start-exam", "", instant, 409, "empty_quiz")
	call(t, "POST", path+"/questions", strings.Replace(single, `"correct_index":0,`, "", 1), instant, 400, "invalid_question")

	var first, second store.Question
	call(t, "POST", path+"/questions", single, instant, 201, &first)
	call(t, "POST", path+"/questions", binary, instant, 201, &second)
	firstPath := fmt.Sprintf("%s/questions/%d", path, first.ID)
	order := fmt.Sprintf(`{"question_ids":[%d,%d]}`, second.ID, first.ID)
	var latest store.QuizDetail
	call(t, "PUT", firstPath, strings.Replace(single, "A question", "Edited question", 1), instant, 200, &first)

	t.Run("atomic reorder and explicit positions", func(t *testing.T) {
		call(t, "PUT", path+"/questions/reorder", fmt.Sprintf(`{"question_ids":[%d,%d]}`, first.ID, first.ID), instant, 400, "invalid_question_order")
		if _, err := pool.Exec(ctx, `
			CREATE FUNCTION reject_position_change() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF NEW.position = 1 THEN RAISE EXCEPTION 'forced reorder failure'; END IF;
				RETURN NEW;
			END $$;
			CREATE TRIGGER reject_position BEFORE UPDATE OF position ON questions
			FOR EACH ROW EXECUTE FUNCTION reject_position_change();
		`); err != nil {
			t.Fatal(err)
		}
		call(t, "PUT", path+"/questions/reorder", order, instant, 500, "internal_error")
		call(t, "GET", path, "", instant, 200, &latest)
		if len(latest.Questions) != 2 || latest.Questions[0].ID != first.ID || latest.Questions[1].ID != second.ID {
			t.Fatalf("failed reorder modified questions: %+v", latest.Questions)
		}
		if _, err := pool.Exec(ctx, "DROP TRIGGER reject_position ON questions"); err != nil {
			t.Fatal(err)
		}
		call(t, "PUT", path+"/questions/reorder", order, instant, 204, nil)
		call(t, "GET", path, "", instant, 200, &latest)
		if len(latest.Questions) != 2 || latest.Questions[0].ID != second.ID || latest.Questions[0].Position != 0 ||
			latest.Questions[1].ID != first.ID || latest.Questions[1].Position != 1 {
			t.Fatalf("wrong order: %+v", latest.Questions)
		}
	})

	var exam store.Exam
	call(t, "POST", path+"/start-exam", "", instant, 201, &exam)
	examPath := fmt.Sprintf("%s/exams/%d", path, exam.ID)
	t.Run("live events", func(t *testing.T) {
		streamPath := fmt.Sprintf("/teacher/exams/%d/events", exam.ID)
		call(t, "GET", streamPath, "", nil, 401, "owner_required")
		call(t, "GET", streamPath, "", otherInstant, 404, "not_found")
		call(t, "GET", streamPath, "", teacher, 404, "not_found")
		server := httptest.NewServer(handler)
		defer server.Close()
		streamCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		request, err := http.NewRequestWithContext(streamCtx, "GET", server.URL+"/api"+streamPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(instant)
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" || response.Header.Get("X-Accel-Buffering") != "no" || response.Header.Get("Cache-Control") != "no-cache" {
			t.Fatalf("bad stream response: %v", response)
		}
		reader := bufio.NewReader(response.Body)
		readEvent := func(kind string, target any) {
			t.Helper()
			line, err := reader.ReadString('\n')
			if err != nil || line != "event: "+kind+"\n" {
				t.Fatalf("event %q: %q %v", kind, line, err)
			}
			line, err = reader.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), target); err != nil {
				t.Fatal(err)
			}
			if line, err = reader.ReadString('\n'); err != nil || line != "\n" {
				t.Fatalf("event terminator: %q %v", line, err)
			}
		}
		var snapshot store.LiveSnapshot
		readEvent("snapshot", &snapshot)
		if snapshot.Exam.ID != exam.ID || snapshot.Counts["total"] != 0 {
			t.Fatalf("bad snapshot: %+v", snapshot)
		}
		_, participant, err := quizzes.Students().Join(ctx, exam.JoinCode, "Live", "Student", "live-id")
		if err != nil {
			t.Fatal(err)
		}
		var joined store.LiveParticipant
		readEvent("participant_joined", &joined)
		if joined.ID != participant.ID || joined.Status != "not_started" || joined.AnsweredCount != 0 {
			t.Fatalf("bad join: %+v", joined)
		}
		cancel()
		response.Body.Close()
		for deadline := time.Now().Add(time.Second); quizzes.Events.SubscriberCount(exam.ID) != 0; {
			if time.Now().After(deadline) {
				t.Fatal("subscriber leaked after disconnect")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM participants WHERE id=$1`, participant.ID); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("scope every route", func(t *testing.T) {
		for _, route := range []struct{ method, path, body string }{
			{"GET", path, ""}, {"PUT", path, instantInput}, {"DELETE", path, ""}, {"POST", path + "/duplicate", ""},
			{"POST", path + "/questions", single}, {"PUT", firstPath, single}, {"DELETE", firstPath, ""},
			{"PUT", path + "/questions/reorder", order}, {"POST", path + "/start-exam", ""},
			{"GET", path + "/exams", ""}, {"GET", examPath, ""}, {"POST", examPath + "/close", ""}, {"GET", examPath + "/participants", ""},
		} {
			call(t, route.method, route.path, route.body, nil, 401, "owner_required")
			for _, owner := range []*http.Cookie{otherInstant, teacher} {
				call(t, route.method, route.path, route.body, owner, 404, "not_found")
			}
		}
		call(t, "GET", accountPath, "", instant, 404, "not_found")
		call(t, "GET", accountPath, "", otherTeacher, 404, "not_found")
		call(t, "PUT", fmt.Sprintf("%s/questions/%d", accountPath, first.ID), single, teacher, 404, "not_found")
		call(t, "GET", fmt.Sprintf("%s/exams/%d", accountPath, exam.ID), "", teacher, 404, "not_found")
		var list []store.Quiz
		call(t, "GET", "/quizzes", "", teacher, 200, &list)
		if len(list) != 1 || list[0].ID != account.ID {
			t.Fatalf("unexpected quiz list: %+v", list)
		}
	})

	t.Run("lock and snapshot", func(t *testing.T) {
		call(t, "PUT", firstPath, single, instant, 409, "quiz_locked")
		call(t, "DELETE", firstPath, "", instant, 409, "quiz_locked")
		call(t, "POST", path+"/questions", single, instant, 409, "quiz_locked")
		call(t, "PUT", path+"/questions/reorder", order, instant, 409, "quiz_locked")
		call(t, "DELETE", path, "", instant, 409, "quiz_locked")
		call(t, "PUT", path, `{"title":"Renamed","entry_window_sec":600,"duration_sec":300,"allow_back":true}`, instant, 200, nil)
		call(t, "GET", examPath, "", instant, 200, &exam)
		if exam.QuizInput != quiz.QuizInput || exam.EntryEndsAt.Sub(exam.StartsAt) != 120*time.Second || exam.Phase != "open" {
			t.Fatalf("bad snapshot: %+v", exam)
		}
		var copy store.Quiz
		var copied store.QuizDetail
		call(t, "POST", path+"/duplicate", "", instant, 201, &copy)
		copyPath := fmt.Sprintf("/quizzes/%d", copy.ID)
		call(t, "GET", copyPath, "", instant, 200, &copied)
		if copied.Locked || copied.Title != "Renamed" || len(copied.Questions) != 2 ||
			copied.Questions[0].ID == second.ID || copied.Questions[0].Prompt != second.Prompt ||
			copied.Questions[1].Prompt != first.Prompt {
			t.Fatalf("bad duplicate: %+v", copied)
		}
		call(t, "DELETE", fmt.Sprintf("%s/questions/%d", copyPath, copied.Questions[0].ID), "", instant, 204, nil)
		call(t, "DELETE", copyPath, "", instant, 204, nil)
	})

	t.Run("code collisions retry and resolve reveals only join info", func(t *testing.T) {
		var secondExam store.Exam
		if _, err := pool.Exec(ctx, `
			CREATE SEQUENCE force_collision;
			CREATE FUNCTION force_code_collision() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN
				IF nextval('force_collision') = 1 THEN
					SELECT join_code INTO NEW.join_code FROM sessions ORDER BY id LIMIT 1;
				END IF;
				RETURN NEW;
			END $$;
			CREATE TRIGGER force_collision BEFORE INSERT ON sessions FOR EACH ROW EXECUTE FUNCTION force_code_collision();
		`); err != nil {
			t.Fatal(err)
		}
		call(t, "POST", path+"/start-exam", "", instant, 201, &secondExam)
		var attempts int
		if err := pool.QueryRow(ctx, "SELECT last_value FROM force_collision").Scan(&attempts); err != nil || attempts < 2 {
			t.Fatalf("forced collision did not retry: %d attempts (%v)", attempts, err)
		}
		if exam.JoinCode == secondExam.JoinCode || len(secondExam.JoinCode) != 6 {
			t.Fatalf("invalid or duplicate code: %q", secondExam.JoinCode)
		}
		var listed []store.Exam
		call(t, "GET", path+"/exams", "", instant, 200, &listed)
		if len(listed) != 2 || listed[0].ID != secondExam.ID {
			t.Fatalf("exam listing = %+v", listed)
		}
		var participants store.ParticipantReport
		call(t, "GET", examPath+"/participants", "", instant, 200, &participants)
		if participants.Participants == nil || len(participants.Participants) != 0 {
			t.Fatalf("participants = %+v", participants)
		}
		var public map[string]any
		call(t, "GET", "/join/"+strings.ToLower(exam.JoinCode), "", nil, 200, &public)
		if len(public) != 3 || public["exists"] != true || public["joinable"] != true || public["title"] != quiz.Title {
			t.Fatalf("public resolve = %+v", public)
		}
		var closed store.Exam
		call(t, "POST", examPath+"/close", "", instant, 200, &closed)
		if closed.Phase != "in_progress" || !closed.EntryEndsAt.Before(exam.EntryEndsAt) {
			t.Fatalf("early close did not shorten entry: %+v", closed)
		}
		call(t, "GET", "/join/"+exam.JoinCode, "", nil, 200, &public)
		if public["joinable"] != false {
			t.Fatal("closed exam still joinable")
		}
	})

	t.Run("instant expiry cascades; accounts persist", func(t *testing.T) {
		var quizExpiry, examExpiry time.Time
		err := pool.QueryRow(ctx, "SELECT quizzes.expires_at, sessions.expires_at FROM quizzes JOIN sessions ON quizzes.id = sessions.quiz_id WHERE sessions.id = $1", exam.ID).
			Scan(&quizExpiry, &examExpiry)
		if err != nil || !quizExpiry.Equal(examExpiry) || quizExpiry.Sub(expiry).Abs() > time.Microsecond {
			t.Fatalf("quiz and exam expiry = %v and %v, want %v (%v)", quizExpiry, examExpiry, expiry, err)
		}
		if _, err := pool.Exec(ctx, "UPDATE quizzes SET expires_at = now() - interval '1 second' WHERE id = $1", quiz.ID); err != nil {
			t.Fatal(err)
		}
		if err := authStore.Cleanup(ctx); err != nil {
			t.Fatal(err)
		}
		var missing store.ResolvedExam
		call(t, "GET", "/join/"+exam.JoinCode, "", nil, 200, &missing)
		if missing.Exists || missing.Joinable || missing.Title != "" {
			t.Fatalf("expired exam still visible: %+v", missing)
		}
		call(t, "GET", accountPath, "", teacher, 200, &latest)
	})
}
