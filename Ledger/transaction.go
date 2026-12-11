package ledger

import (
	"database/sql"
	"errors"
	"time"
)

type Transaction struct {
	id          int
	amount      float64
	category    string
	description string
	date        string
}

func (t Transaction) Validate() error {
	if t.amount <= 0 {
		return ErrNegativeAmount
	} else if t.category == "" {
		return ErrNullCategory
	}
	return nil
}

func NewTransaction(amount float64, category string, description string, date string) Transaction {
	return Transaction{amount: amount, category: category, description: description, date: date}
}

func (t Transaction) Id() int {
	return t.id
}

func (t Transaction) Amount() float64 {
	return t.amount
}

func (t Transaction) Category() string {
	return t.category
}

func (t Transaction) Description() string {
	return t.description
}

func (t Transaction) Date() string {
	return t.date
}

func AddTransaction(tx Transaction) error {
	return tx.Save()
}

// Save записывает расход и заполняет ID после успешного COMMIT.
func (tx *Transaction) Save() error {
	if err := tx.Validate(); err != nil {
		return err
	}
	date, err := transactionDate(tx.date)
	if err != nil {
		return err
	}
	conn, err := database()
	if err != nil {
		return err
	}
	dbTx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer dbTx.Rollback()

	// Расходы одной категории проверяем по очереди, удерживая блокировку до COMMIT.
	var limit string
	err = dbTx.QueryRow("SELECT limit_amount FROM budgets WHERE category = $1 FOR UPDATE", tx.category).Scan(&limit)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBudget
	}
	if err != nil {
		return err
	}

	// PostgreSQL сравнивает суммы с той же точностью NUMERIC, что и при вставке.
	var exceeded bool
	err = dbTx.QueryRow(`
		SELECT COALESCE(SUM(amount), 0) + $2::numeric(14,2) > $3::numeric
		FROM expenses WHERE category = $1`, tx.category, tx.amount, limit).Scan(&exceeded)
	if err != nil {
		return err
	}
	if exceeded {
		return ErrBudget
	}

	var id int
	var amount float64
	err = dbTx.QueryRow(`
		INSERT INTO expenses (amount, category, description, date)
		VALUES ($1, $2, $3, $4)
		RETURNING id, amount`, tx.amount, tx.category, tx.description, date).Scan(&id, &amount)
	if err != nil {
		return err
	}
	if err := dbTx.Commit(); err != nil {
		return err
	}
	tx.id = id
	tx.amount = amount
	tx.date = date.Format(time.DateOnly)
	return nil
}

func transactionDate(value string) (time.Time, error) {
	if value == "" {
		return time.Now(), nil
	}
	for _, layout := range []string{time.DateOnly, "02.01.2006"} {
		if date, err := time.Parse(layout, value); err == nil {
			return date, nil
		}
	}
	return time.Time{}, ErrInvalidDate
}

func ListTransactions() ([]Transaction, error) {
	conn, err := database()
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(`
		SELECT id, amount, category, COALESCE(description, ''), date
		FROM expenses ORDER BY date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	transactions := []Transaction{}
	for rows.Next() {
		var tx Transaction
		var date time.Time
		if err := rows.Scan(&tx.id, &tx.amount, &tx.category, &tx.description, &date); err != nil {
			return nil, err
		}
		tx.date = date.Format(time.DateOnly)
		transactions = append(transactions, tx)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return transactions, nil
}
