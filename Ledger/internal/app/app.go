package app

import (
	"context"
	"database/sql"
	"log"

	"Ledger/internal/cache"
	"Ledger/internal/db"
	"Ledger/internal/repository/pg"
	"Ledger/internal/service"
)

type App struct {
	*service.Ledger
	DB    *sql.DB
	cache *cache.Client
}

func Open(ctx context.Context) (*App, error) {
	conn, err := db.Open(ctx)
	if err != nil {
		return nil, err
	}
	log.Println("Ledger: подключение к PostgreSQL установлено")
	app := &App{
		DB:     conn,
		cache:  cache.Open(ctx),
		Ledger: service.New(pg.New(conn)),
	}
	if err := ctx.Err(); err != nil {
		app.Reset()
		return nil, err
	}
	return app, nil
}

func (a *App) Reset() {
	a.cache.Close()
	a.DB.Close()
}
