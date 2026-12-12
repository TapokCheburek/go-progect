package pg

import (
	"context"
	"database/sql"

	"Ledger/internal/domain"
)

// Оба репозитория работают с пулом *sql.DB или с одной *sql.Tx.
type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type Repositories struct {
	db *sql.DB
}

func New(db *sql.DB) *Repositories {
	return &Repositories{db: db}
}

func (r *Repositories) Budgets() domain.BudgetRepository {
	return BudgetRepository{db: r.db}
}

func (r *Repositories) Transactions() domain.TransactionRepository {
	return TransactionRepository{db: r.db}
}

func (r *Repositories) InTransaction(ctx context.Context, run func(domain.BudgetRepository, domain.TransactionRepository) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := run(BudgetRepository{db: tx}, TransactionRepository{db: tx}); err != nil {
		return err
	}
	return tx.Commit()
}
