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
	return a.RegisterClaim(ctx, email, passwordHash, token, expires, nil)
}

func (a *Auth) RegisterClaim(ctx context.Context, email, passwordHash string, token []byte, expires time.Time, instant []byte) error {
	params := db.RegisterTeacherParams{
		Email: email, PasswordHash: passwordHash, TokenHash: tokenHash(token), ExpiresAt: timestamp(expires),
	}
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		id, err := a.queries.WithTx(tx).RegisterTeacher(ctx, params)
		if err != nil || instant == nil {
			return err
		}
		return claimWorkspace(ctx, tx, id, instant)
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
	return a.NewSessionClaim(ctx, id, token, expires, nil)
}

func (a *Auth) NewSessionClaim(ctx context.Context, id int64, token []byte, expires time.Time, instant []byte) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := a.queries.WithTx(tx).CreateTeacherSession(ctx, db.CreateTeacherSessionParams{
			ID: id, TokenHash: tokenHash(token), ExpiresAt: timestamp(expires),
		}); err != nil {
			return err
		}
		if instant == nil {
			return nil
		}
		return claimWorkspace(ctx, tx, id, instant)
	})
}

func claimWorkspace(ctx context.Context, tx pgx.Tx, accountID int64, token []byte) error {
	var instantID int64
	if err := tx.QueryRow(ctx, `SELECT id FROM temp_owners WHERE token_hash=$1 AND expires_at>now() FOR UPDATE`, tokenHash(token)).Scan(&instantID); err != nil {
		return translateNotFound(err)
	}
	rows, err := tx.Query(ctx, `UPDATE quizzes SET owner_id=$1,temp_owner_id=NULL,expires_at=NULL WHERE temp_owner_id=$2 RETURNING id`, accountID, instantID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE sessions SET expires_at=NULL WHERE quiz_id=ANY($1::bigint[])`, ids); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM temp_owners WHERE id=$1`, instantID)
	return err
}

func (a *Auth) Teacher(ctx context.Context, token []byte) (int64, error) {
	id, err := a.queries.TeacherForSession(ctx, tokenHash(token))
	return id, translateNotFound(err)
}

func (a *Auth) DeleteSession(ctx context.Context, token []byte) error {
	_, err := a.pool.Exec(ctx, `DELETE FROM teacher_sessions ts USING users u WHERE ts.user_id=u.id AND u.role='teacher' AND ts.token_hash=$1`, tokenHash(token))
	return err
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
	if err := NewStudentStore(a.pool).sweepLinked(ctx, 0); err != nil {
		return err
	}
	return a.queries.DeleteTempOwner(ctx, tokenHash(token))
}

func (a *Auth) Cleanup(ctx context.Context) error {
	if err := NewStudentStore(a.pool).sweepLinked(ctx, 0); err != nil {
		return err
	}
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
