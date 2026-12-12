package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func Open(ctx context.Context) (*sql.DB, error) {
	conn, err := sql.Open("pgx", dsn())
	if err != nil {
		return nil, fmt.Errorf("открытие PostgreSQL: %w", err)
	}

	conn.SetMaxOpenConns(10)
	conn.SetMaxIdleConns(5)

	if err := conn.PingContext(ctx); err != nil {
		conn.Close()
		var configErr *pgconn.ParseConfigError
		if errors.As(err, &configErr) {
			return nil, errors.New("некорректные параметры PostgreSQL, проверьте DATABASE_URL или DB_*")
		}
		return nil, fmt.Errorf("подключение к PostgreSQL: %w", err)
	}
	return conn, nil
}

func dsn() string {
	if value := os.Getenv("DATABASE_URL"); value != "" {
		return value
	}
	address := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(env("DB_USER", "postgres"), env("DB_PASS", "postgres")),
		Host:     net.JoinHostPort(env("DB_HOST", "localhost"), env("DB_PORT", "5432")),
		Path:     "/" + env("DB_NAME", "cashapp"),
		RawQuery: "sslmode=disable",
	}
	return address.String()
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
