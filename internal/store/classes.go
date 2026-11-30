package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"quickquiz/internal/store/db"
)

type Class struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

func classView(row db.Class) Class {
	return Class{row.ID, row.Name, row.Description.String, row.CreatedAt.Time}
}

func (s *Quizzes) Classes(ctx context.Context, owner int64) ([]Class, error) {
	rows, err := s.queries.ListClasses(ctx, owner)
	result := make([]Class, 0, len(rows))
	for _, row := range rows {
		result = append(result, classView(row))
	}
	return result, err
}

func (s *Quizzes) CreateClass(ctx context.Context, owner int64, name, description string) (Class, error) {
	row, err := s.queries.CreateClass(ctx, db.CreateClassParams{OwnerID: owner, Name: name, Description: pgtype.Text{String: description, Valid: description != ""}})
	return classView(row), err
}

func (s *Quizzes) RenameClass(ctx context.Context, owner, id int64, name string) (Class, error) {
	row, err := s.queries.RenameClass(ctx, db.RenameClassParams{OwnerID: owner, ID: id, Name: name})
	return classView(row), translateNotFound(err)
}

func (s *Quizzes) DeleteClass(ctx context.Context, owner, id int64) error {
	n, err := s.queries.DeleteClass(ctx, db.DeleteClassParams{OwnerID: owner, ID: id})
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func (s *Quizzes) MoveQuiz(ctx context.Context, owner pgtype.Int8, id int64, class pgtype.Int8) error {
	n, err := s.queries.MoveQuiz(ctx, db.MoveQuizParams{OwnerID: owner, QuizID: id, ClassID: class})
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}
