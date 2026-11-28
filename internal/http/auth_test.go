package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"quickquiz/internal/store"
)

type memoryAuth struct {
	email, hash      string
	teacher, instant string
}

func (memory *memoryAuth) Register(_ context.Context, email, hash string, token []byte, _ time.Time) error {
	if memory.email == email {
		return store.ErrConflict
	}
	memory.email, memory.hash, memory.teacher = email, hash, string(token)
	return nil
}

func (memory *memoryAuth) ByEmail(_ context.Context, email string) (int64, string, error) {
	if email != memory.email {
		return 0, "", store.ErrNotFound
	}
	return 10, memory.hash, nil
}

func (memory *memoryAuth) NewSession(_ context.Context, _ int64, token []byte, _ time.Time) error {
	memory.teacher = string(token)
	return nil
}

func (memory *memoryAuth) Teacher(_ context.Context, token []byte) (int64, error) {
	if memory.teacher != string(token) {
		return 0, store.ErrNotFound
	}
	return 10, nil
}

func (memory *memoryAuth) DeleteSession(_ context.Context, token []byte) error {
	if memory.teacher == string(token) {
		memory.teacher = ""
	}
	return nil
}

func (memory *memoryAuth) NewTempOwner(_ context.Context, token []byte, _ time.Time) error {
	memory.instant = string(token)
	return nil
}

func (memory *memoryAuth) TempOwner(_ context.Context, token []byte) (int64, error) {
	if memory.instant != string(token) {
		return 0, store.ErrNotFound
	}
	return 20, nil
}

func (memory *memoryAuth) DeleteTempOwner(_ context.Context, token []byte) error {
	if memory.instant == string(token) {
		memory.instant = ""
	}
	return nil
}

func testAuth(memory *memoryAuth) *Auth {
	return NewAuth(memory, slog.New(slog.NewTextHandler(io.Discard, nil)), true, time.Hour, time.Hour)
}

func TestCurrentOwner(t *testing.T) {
	teacherToken, instantToken := strings.Repeat("t", 32), strings.Repeat("i", 32)
	auth := testAuth(&memoryAuth{teacher: teacherToken, instant: instantToken})
	for _, test := range []struct {
		name, teacher, instant string
		want                   Owner
	}{
		{"no cookies", "", "", Owner{Kind: Anonymous}},
		{"instant only", "", instantToken, Owner{Kind: Instant, ID: 20}},
		{"teacher only", teacherToken, "", Owner{Kind: Teacher, ID: 10}},
		{"teacher takes precedence", teacherToken, instantToken, Owner{Kind: Teacher, ID: 10}},
		{"unrecognized teacher falls back", strings.Repeat("x", 32), instantToken, Owner{Kind: Instant, ID: 20}},
		{"malformed teacher falls back", "bad", instantToken, Owner{Kind: Instant, ID: 20}},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/owner", nil)
			for name, token := range map[string]string{teacherCookie: test.teacher, instantCookie: test.instant} {
				if token != "" {
					request.AddCookie(&http.Cookie{Name: "__Host-" + name, Value: base64.RawURLEncoding.EncodeToString([]byte(token))})
				}
			}
			handler := auth.WithCurrentOwner(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := CurrentOwner(r.Context()); got != test.want {
					t.Errorf("CurrentOwner = %+v, want %+v", got, test.want)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusNoContent {
				t.Fatalf("handler not reached: %d", response.Code)
			}
		})
	}
}

func TestAuthLifecycle(t *testing.T) {
	memory := &memoryAuth{}
	routes := testAuth(memory).Routes()
	send := func(method, path, body string, status int, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		for _, cookie := range cookies {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response
	}
	cookieFrom := func(response *httptest.ResponseRecorder, name string, expired bool) *http.Cookie {
		t.Helper()
		cookies := response.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("expected one %s cookie, got %v", name, cookies)
		}
		cookie := cookies[0]
		if cookie.Name != "__Host-"+name || !cookie.Secure || !cookie.HttpOnly ||
			cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" {
			t.Fatalf("invalid cookie attributes: %v", cookie)
		}
		if expired {
			if cookie.MaxAge != -1 || cookie.Value != "" || !cookie.Expires.Before(time.Now()) {
				t.Fatalf("cookie was not cleared: %v", cookie)
			}
		} else if !cookie.Expires.After(time.Now()) || len(cookie.Value) != 43 {
			t.Fatalf("invalid live cookie: %v", cookie)
		}
		return cookie
	}
	ownerIs := func(want OwnerKind, cookies ...*http.Cookie) {
		t.Helper()
		response := send("GET", "/api/owner", "", 200, cookies...)
		var fields map[string]OwnerKind
		if err := json.Unmarshal(response.Body.Bytes(), &fields); err != nil || len(fields) != 1 || fields["kind"] != want {
			t.Fatalf("owner response = %s, want kind %q only", response.Body, want)
		}
	}

	instant := cookieFrom(send("POST", "/api/auth/instant", "", 201), "qq_instant", false)
	repeated := send("POST", "/api/auth/instant", "", 200, instant)
	if len(repeated.Result().Cookies()) != 0 {
		t.Fatal("starting again replaced the instant workspace")
	}
	const credentials = `{"email":" Teacher@Example.com ","password":"a long test password"}`
	teacher := cookieFrom(send("POST", "/api/auth/register", credentials, 201, instant), "qq_teacher", false)
	if memory.email != "teacher@example.com" || !strings.HasPrefix(memory.hash, "$argon2id$") {
		t.Fatalf("registration did not normalize email and hash password")
	}
	send("POST", "/api/auth/register", credentials, 409)
	ownerIs(Teacher, teacher, instant)
	send("POST", "/api/auth/instant/exit", "", 409, teacher, instant)
	cookieFrom(send("POST", "/api/auth/logout", "", 204, teacher, instant), "qq_teacher", true)
	ownerIs(Instant, teacher, instant)
	ownerIs(Anonymous, teacher)
	send("POST", "/api/auth/login", `{"email":"teacher@example.com","password":"incorrect password"}`, 401)
	loggedIn := cookieFrom(send("POST", "/api/auth/login", credentials, 200), "qq_teacher", false)
	ownerIs(Teacher, loggedIn, instant)
	cookieFrom(send("POST", "/api/auth/instant/exit", "", 204, instant), "qq_instant", true)
	ownerIs(Anonymous, instant)
}
