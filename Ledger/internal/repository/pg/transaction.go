package pg

import (
	"context"
	"time"

	"Ledger/internal/domain"
)

type TransactionRepository struct {
	db executor
}

func (r TransactionRepository) Add(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO expenses (amount, category, description, date)
		VALUES ($1, $2, $3, $4)
		RETURNING id, amount`, tx.Amount, tx.Category, tx.Description, tx.Date).Scan(&tx.ID, &tx.Amount)
	if err != nil {
		return domain.Transaction{}, err
	}
	return tx, nil
}

func (r TransactionRepository) List(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, amount, category, COALESCE(description, ''), date
		FROM expenses ORDER BY date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	transactions := []domain.Transaction{}
	for rows.Next() {
		var tx domain.Transaction
		var date time.Time
		if err := rows.Scan(&tx.ID, &tx.Amount, &tx.Category, &tx.Description, &date); err != nil {
			return nil, err
		}
		tx.Date = date.Format(time.DateOnly)
		transactions = append(transactions, tx)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return transactions, nil
}

func (r TransactionRepository) SumByCategory(ctx context.Context, category string, additionalAmount float64) (float64, error) {
	var total float64
	// Округляем новый расход так же, как при записи в expenses.amount.
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0) + $2::numeric(14,2)
		FROM expenses WHERE category = $1`, category, additionalAmount).Scan(&total)
	return total, err
}

func (r TransactionRepository) Categories(ctx context.Context, from, to string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT category FROM expenses
		WHERE date BETWEEN $1 AND $2`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var categories []string
	for rows.Next() {
		var category string
		if err := rows.Scan(&category); err != nil {
			return nil, err
		}
		categories = append(categories, category)
	}
	return categories, rows.Err()
}

func (r TransactionRepository) SumForPeriod(ctx context.Context, category, from, to string) (float64, error) {
	var sum float64
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0) FROM expenses
		WHERE category = $1 AND date BETWEEN $2 AND $3`, category, from, to).Scan(&sum)
	return sum, err
}
