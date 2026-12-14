package pg

import (
	"context"
	"database/sql"
	"errors"

	"Ledger/internal/domain"
	"Ledger/internal/identity"
)

type BudgetRepository struct {
	db executor
}

func (r BudgetRepository) Save(ctx context.Context, budget domain.Budget) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO budgets (user_id, category, limit_amount)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount`,
		identity.UserID(ctx), budget.Category, budget.Limit)
	return err
}

func (r BudgetRepository) GetByCategory(ctx context.Context, category string) (domain.Budget, bool, error) {
	// Блокировка удерживается до завершения транзакции добавления расхода.
	var limit float64
	err := r.db.QueryRowContext(ctx,
		"SELECT limit_amount FROM budgets WHERE user_id = $1 AND category = $2 FOR UPDATE",
		identity.UserID(ctx), category).Scan(&limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, false, nil
	}
	if err != nil {
		return domain.Budget{}, false, err
	}
	return domain.Budget{Category: category, Limit: limit}, true, nil
}

func (r BudgetRepository) List(ctx context.Context) ([]domain.Budget, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT category, limit_amount FROM budgets WHERE user_id = $1 ORDER BY category", identity.UserID(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	budgets := []domain.Budget{}
	for rows.Next() {
		var budget domain.Budget
		if err := rows.Scan(&budget.Category, &budget.Limit); err != nil {
			return nil, err
		}
		budgets = append(budgets, budget)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return budgets, nil
}
