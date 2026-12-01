package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"quickquiz/internal/auth"
	"quickquiz/internal/store"
)

type AuthStore interface {
	Register(context.Context, string, string, []byte, time.Time) error
	ByEmail(context.Context, string) (int64, string, error)
	NewSession(context.Context, int64, []byte, time.Time) error
	Teacher(context.Context, []byte) (int64, error)
	DeleteSession(context.Context, []byte) error
	NewTempOwner(context.Context, []byte, time.Time) error
	TempOwner(context.Context, []byte) (int64, error)
	DeleteTempOwner(context.Context, []byte) error
}

type claimAuthStore interface {
	RegisterClaim(context.Context, string, string, []byte, time.Time, []byte) error
	NewSessionClaim(context.Context, int64, []byte, time.Time, []byte) error
}

type Auth struct {
	store               AuthStore
	log                 *slog.Logger
	secure              bool
	sessionTTL, tempTTL time.Duration
	passwordSlots       chan struct{}
	credentialLimit     studentRateLimiter
	rates               RateLimits
	participantTTL      time.Duration
}
type RateLimits struct{ Join, Start, Answer, Credential, Resolve, ResolveTotal int }

func NewAuth(s AuthStore, log *slog.Logger, secure bool, sessionTTL, tempTTL time.Duration) *Auth {
	return &Auth{store: s, log: log, secure: secure, sessionTTL: sessionTTL, tempTTL: tempTTL, passwordSlots: make(chan struct{}, 2), rates: RateLimits{600, 300, 180, 20, 120, 1800}, participantTTL: 24 * time.Hour}
}
func (a *Auth) ConfigureLimits(rates RateLimits, participantTTL time.Duration) {
	a.rates = rates
	a.participantTTL = participantTTL
}

type OwnerKind string

const (
	Anonymous OwnerKind = "anonymous"
	Teacher   OwnerKind = "teacher"
	Instant   OwnerKind = "instant"
)

type Owner struct {
	Kind OwnerKind `json:"kind"`
	ID   int64     `json:"-"`
}

type ownerKey struct{}

func CurrentOwner(ctx context.Context) Owner {
	if o, ok := ctx.Value(ownerKey{}).(Owner); ok {
		return o
	}
	return Owner{Kind: Anonymous}
}

const teacherCookie = "qq_teacher"
const instantCookie = "qq_instant"
const studentAccountCookie = "qq_student_account"

func (a *Auth) cookieName(name string) string {
	if a.secure {
		return "__Host-" + name
	}
	return name
}

func (a *Auth) token(r *http.Request, name string) []byte {
	c, err := r.Cookie(a.cookieName(name))
	if err != nil || len(c.Value) != base64.RawURLEncoding.EncodedLen(32) {
		return nil
	}
	token, err := base64.RawURLEncoding.Strict().DecodeString(c.Value)
	if err != nil {
		return nil
	}
	return token
}

func (a *Auth) setCookie(w http.ResponseWriter, name string, token []byte, expiry time.Time) {
	cookie := &http.Cookie{Name: a.cookieName(name), Path: "/", HttpOnly: true, Secure: a.secure,
		SameSite: http.SameSiteLaxMode, Value: base64.RawURLEncoding.EncodeToString(token), Expires: expiry}
	if token == nil {
		cookie.MaxAge = -1
	}
	http.SetCookie(w, cookie)
}

func (a *Auth) WithCurrentOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := Owner{Kind: Anonymous}
		for _, candidate := range []struct {
			kind   OwnerKind
			cookie string
			lookup func(context.Context, []byte) (int64, error)
		}{
			{Teacher, teacherCookie, a.store.Teacher},
			{Instant, instantCookie, a.store.TempOwner},
		} {
			token := a.token(r, candidate.cookie)
			if token == nil {
				continue
			}
			id, err := candidate.lookup(r.Context(), token)
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			if err != nil {
				a.internalError(w, r, err)
				return
			}
			o = Owner{Kind: candidate.kind, ID: id}
			break
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ownerKey{}, o)))
	})
}

func (a *Auth) Routes(quizzes ...*store.Quizzes) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/register", a.credentials(true))
	mux.HandleFunc("POST /api/auth/login", a.credentials(false))
	mux.HandleFunc("POST /api/student/auth/register", a.credentials(true, true))
	mux.HandleFunc("POST /api/student/auth/login", a.credentials(false, true))
	mux.HandleFunc("POST /api/student/auth/logout", a.studentLogout)
	mux.HandleFunc("GET /api/student/owner", a.studentOwner)
	mux.HandleFunc("POST /api/auth/logout", a.logout)
	mux.Handle("POST /api/auth/instant", a.WithCurrentOwner(http.HandlerFunc(a.instant)))
	mux.Handle("POST /api/auth/instant/exit", a.WithCurrentOwner(http.HandlerFunc(a.exitInstant)))
	mux.Handle("GET /api/owner", a.WithCurrentOwner(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, CurrentOwner(r.Context()))
	})))
	for _, quizStore := range quizzes {
		newQuizAPI(a, quizStore).register(mux)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { problem(w, http.StatusNotFound, "not_found") })
	guard := http.NewCrossOriginProtection()
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		problem(w, http.StatusForbidden, "cross_origin_request")
	}))
	return guard.Handler(mux)
}

func (a *Auth) credentials(register bool, studentRole ...bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		isStudent := len(studentRole) > 0 && studentRole[0]
		if !a.credentialLimit.allow(clientKey(r), a.rates.Credential, time.Now()) {
			w.Header().Set("Retry-After", "60")
			problem(w, http.StatusTooManyRequests, "try_again")
			return
		}
		var body struct {
			Email           string `json:"email"`
			Password        string `json:"password"`
			SaveCurrentWork bool   `json:"save_current_work"`
			LinkCode        string `json:"link_code"`
		}
		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if contentType != "application/json" {
			problem(w, http.StatusUnsupportedMediaType, "invalid_request")
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF {
			problem(w, http.StatusBadRequest, "invalid_request")
			return
		}
		email := strings.ToLower(strings.TrimSpace(body.Email))
		addr, err := mail.ParseAddress(email)
		if err != nil || addr.Address != email || len(email) > 254 || len(body.Password) < 12 || len(body.Password) > 1024 {
			problem(w, http.StatusBadRequest, "invalid_credentials_input")
			return
		}
		select {
		case a.passwordSlots <- struct{}{}:
			defer func() { <-a.passwordSlots }()
		default:
			w.Header().Set("Retry-After", "1")
			problem(w, http.StatusTooManyRequests, "try_again")
			return
		}
		token, err := newToken()
		if err != nil {
			a.internalError(w, r, err)
			return
		}
		expiry := time.Now().Add(a.sessionTTL)
		if isStudent {
			if body.SaveCurrentWork {
				problem(w, 400, "invalid_request")
				return
			}
			a.studentCredentials(w, r, register, email, body.Password, token, expiry, body.LinkCode)
			return
		}
		if body.LinkCode != "" {
			problem(w, 400, "invalid_request")
			return
		}
		var instant []byte
		var claimStore claimAuthStore
		if body.SaveCurrentWork {
			instant = a.token(r, instantCookie)
			if instant == nil {
				problem(w, http.StatusConflict, "workspace_unavailable")
				return
			}
			var ok bool
			claimStore, ok = a.store.(claimAuthStore)
			if !ok {
				a.internalError(w, r, errors.New("claim unavailable"))
				return
			}
		}
		if register {
			hash, err := auth.HashPassword(body.Password)
			if err != nil {
				a.internalError(w, r, err)
				return
			}
			if claimStore != nil {
				err = claimStore.RegisterClaim(r.Context(), email, hash, token, expiry, instant)
			} else {
				err = a.store.Register(r.Context(), email, hash, token, expiry)
			}
			if err != nil {
				if errors.Is(err, store.ErrConflict) {
					problem(w, http.StatusConflict, "email_in_use")
				} else if errors.Is(err, store.ErrNotFound) {
					problem(w, http.StatusConflict, "workspace_unavailable")
				} else {
					a.internalError(w, r, err)
				}
				return
			}
			if instant != nil {
				a.setCookie(w, instantCookie, nil, time.Time{})
			}
			a.setCookie(w, teacherCookie, token, expiry)
			writeJSON(w, http.StatusCreated, Owner{Kind: Teacher})
			return
		}
		id, hash, err := a.store.ByEmail(r.Context(), email)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			a.internalError(w, r, err)
			return
		}
		missing := errors.Is(err, store.ErrNotFound)
		if missing {
			// Spend the same KDF work for unknown accounts; the result is never accepted.
			hash = "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
		}
		if !auth.VerifyPassword(hash, body.Password) || missing {
			problem(w, http.StatusUnauthorized, "invalid_credentials")
			return
		}
		if claimStore != nil {
			err = claimStore.NewSessionClaim(r.Context(), id, token, expiry, instant)
		} else {
			err = a.store.NewSession(r.Context(), id, token, expiry)
		}
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				problem(w, http.StatusConflict, "workspace_unavailable")
			} else {
				a.internalError(w, r, err)
			}
			return
		}
		if instant != nil {
			a.setCookie(w, instantCookie, nil, time.Time{})
		}
		a.setCookie(w, teacherCookie, token, expiry)
		writeJSON(w, http.StatusOK, Owner{Kind: Teacher})
	}
}

func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	if token := a.token(r, teacherCookie); token != nil {
		if err := a.store.DeleteSession(r.Context(), token); err != nil {
			a.internalError(w, r, err)
			return
		}
	}
	a.setCookie(w, teacherCookie, nil, time.Unix(1, 0))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) instant(w http.ResponseWriter, r *http.Request) {
	o := CurrentOwner(r.Context())
	if o.Kind != Anonymous {
		writeJSON(w, http.StatusOK, o)
		return
	}
	token, err := newToken()
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	expiry := time.Now().Add(a.tempTTL)
	if err := a.store.NewTempOwner(r.Context(), token, expiry); err != nil {
		a.internalError(w, r, err)
		return
	}
	a.setCookie(w, instantCookie, token, expiry)
	writeJSON(w, http.StatusCreated, Owner{Kind: Instant})
}

func newToken() ([]byte, error) {
	token := make([]byte, 32)
	_, err := rand.Read(token)
	return token, err
}

func (a *Auth) exitInstant(w http.ResponseWriter, r *http.Request) {
	switch CurrentOwner(r.Context()).Kind {
	case Teacher:
		problem(w, http.StatusConflict, "teacher_active")
		return
	case Instant:
		if err := a.store.DeleteTempOwner(r.Context(), a.token(r, instantCookie)); err != nil {
			a.internalError(w, r, err)
			return
		}
	}
	a.setCookie(w, instantCookie, nil, time.Unix(1, 0))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) internalError(w http.ResponseWriter, r *http.Request, err error) {
	// Avoid emitting storage error details, which can include submitted values.
	a.log.ErrorContext(r.Context(), "auth request failed", "method", r.Method, "pattern", r.Pattern, "error_type", fmt.Sprintf("%T", err))
	problem(w, http.StatusInternalServerError, "internal_error")
}

func problem(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
