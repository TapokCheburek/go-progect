package ledger

import (
	"database/sql"
	"log"

	"Ledger/internal/db"
)

func OpenDatabase() (*sql.DB, error) {
	conn, err := db.Open()
	if err != nil {
		return nil, err
	}
	log.Println("Ledger: подключение к PostgreSQL установлено")
	return conn, nil
}
