package ledger

import (
	"database/sql"
	"errors"
	"log"
	"sync/atomic"

	"Ledger/internal/cache"
	"Ledger/internal/db"
)

var pool atomic.Pointer[sql.DB]

func OpenDatabase() (*sql.DB, error) {
	conn, err := db.Open()
	if err != nil {
		return nil, err
	}
	if previous := pool.Swap(conn); previous != nil {
		previous.Close()
	}
	log.Println("Ledger: подключение к PostgreSQL установлено")
	cache.Open()
	return conn, nil
}

func database() (*sql.DB, error) {
	conn := pool.Load()
	if conn == nil {
		return nil, errors.New("Ledger: соединение с PostgreSQL не открыто")
	}
	return conn, nil
}

// Reset закрывает подключения. Временные таблицы теста удаляются вместе с сессией.
func Reset() {
	cache.Close()
	if conn := pool.Swap(nil); conn != nil {
		conn.Close()
	}
}
