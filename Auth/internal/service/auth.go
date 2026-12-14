package service

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"Auth/internal/domain"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type TokenConfig struct {
	Secret   []byte
	Issuer   string
	Audience string
	TTL      time.Duration
}

type Auth struct {
	users     domain.Users
	tokens    TokenConfig
	dummyHash []byte
}

func New(users domain.Users, tokens TokenConfig) (*Auth, error) {
	// Сравнение bcrypt выполняется и для неизвестного адреса.
	dummyHash, err := bcrypt.GenerateFromPassword(nil, bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Auth{users: users, tokens: tokens, dummyHash: dummyHash}, nil
}

func (s *Auth) Register(ctx context.Context, email, password string) (domain.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return domain.User{}, domain.ErrInvalidEmail
	}
	if len(password) < 8 || len(password) > 72 || strings.TrimSpace(password) == "" {
		return domain.User{}, domain.ErrInvalidPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, err
	}
	return s.users.Create(ctx, email, string(hash))
}

func (s *Auth) Login(ctx context.Context, email, password string) (string, int64, error) {
	if len(password) > 72 {
		return "", 0, domain.ErrInvalidCredentials
	}
	email = strings.ToLower(strings.TrimSpace(email))
	user, hash, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, domain.ErrInvalidCredentials) {
		hash = string(s.dummyHash)
	} else if err != nil {
		return "", 0, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || err != nil {
		return "", 0, domain.ErrInvalidCredentials
	}
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   user.ID,
		Issuer:    s.tokens.Issuer,
		Audience:  jwt.ClaimStrings{s.tokens.Audience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(s.tokens.TTL)),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.tokens.Secret)
	return token, int64(s.tokens.TTL / time.Second), err
}
