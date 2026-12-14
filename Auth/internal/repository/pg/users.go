package pg

import (
	"context"
	"database/sql"
	"errors"

	"Auth/internal/domain"
)

type Users struct {
	db *sql.DB
}

func New(db *sql.DB) *Users {
	return &Users{db: db}
}

func (r *Users) Create(ctx context.Context, email, passwordHash string) (domain.User, error) {
	var user domain.User
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO auth.users (email, password_hash) VALUES ($1, $2)
		ON CONFLICT (email) DO NOTHING RETURNING id, email`,
		email, passwordHash).Scan(&user.ID, &user.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, domain.ErrEmailTaken
	}
	return user, err
}

func (r *Users) FindByEmail(ctx context.Context, email string) (domain.User, string, error) {
	var user domain.User
	var hash string
	err := r.db.QueryRowContext(ctx,
		"SELECT id, email, password_hash FROM auth.users WHERE email = $1",
		email).Scan(&user.ID, &user.Email, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, "", domain.ErrInvalidCredentials
	}
	return user, hash, err
}
