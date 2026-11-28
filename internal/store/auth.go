package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"quickquiz/internal/store/db"
)

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("conflict")

type Auth struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewAuth(pool *pgxpool.Pool) *Auth {
	return &Auth{pool: pool, queries: db.New(pool)}
}

func (a *Auth) Register(ctx context.Context, email, passwordHash string, token []byte, expires time.Time) error {
	_, err := a.queries.RegisterTeacher(ctx, db.RegisterTeacherParams{
		Email: email, PasswordHash: passwordHash, TokenHash: tokenHash(token), ExpiresAt: timestamp(expires),
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return ErrConflict
	}
	return err
}

func (a *Auth) ByEmail(ctx context.Context, email string) (int64, string, error) {
	row, err := a.queries.TeacherByEmail(ctx, email)
	return row.ID, row.PasswordHash, translateNotFound(err)
}

func (a *Auth) NewSession(ctx context.Context, id int64, token []byte, expires time.Time) error {
	return a.queries.CreateTeacherSession(ctx, db.CreateTeacherSessionParams{
		UserID: id, TokenHash: tokenHash(token), ExpiresAt: timestamp(expires),
	})
}

func (a *Auth) Teacher(ctx context.Context, token []byte) (int64, error) {
	id, err := a.queries.TeacherForSession(ctx, tokenHash(token))
	return id, translateNotFound(err)
}

func (a *Auth) DeleteSession(ctx context.Context, token []byte) error {
	return a.queries.DeleteTeacherSession(ctx, tokenHash(token))
}

func (a *Auth) NewTempOwner(ctx context.Context, token []byte, expires time.Time) error {
	_, err := a.queries.CreateTempOwner(ctx, db.CreateTempOwnerParams{
		TokenHash: tokenHash(token), ExpiresAt: timestamp(expires),
	})
	return err
}

func (a *Auth) TempOwner(ctx context.Context, token []byte) (int64, error) {
	id, err := a.queries.TempOwnerForToken(ctx, tokenHash(token))
	return id, translateNotFound(err)
}

func (a *Auth) DeleteTempOwner(ctx context.Context, token []byte) error {
	return a.queries.DeleteTempOwner(ctx, tokenHash(token))
}

func (a *Auth) Cleanup(ctx context.Context) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		queries := a.queries.WithTx(tx)
		if err := queries.DeleteExpiredTeacherSessions(ctx); err != nil {
			return err
		}
		if err := queries.DeleteExpiredQuizzes(ctx); err != nil {
			return err
		}
		return queries.DeleteExpiredTempOwners(ctx)
	})
}

func tokenHash(token []byte) []byte {
	digest := sha256.Sum256(token)
	return digest[:]
}

func timestamp(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value.UTC(), Valid: true}
}

func translateNotFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
