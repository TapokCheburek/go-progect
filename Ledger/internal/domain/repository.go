package domain

import "context"

type BudgetRepository interface {
	// Save создаёт бюджет или обновляет лимит существующей категории.
	Save(ctx context.Context, budget Budget) error
	GetByCategory(ctx context.Context, category string) (budget Budget, found bool, err error)
	List(ctx context.Context) ([]Budget, error)
	BudgetVersion(ctx context.Context) (int64, error)
}

type TransactionRepository interface {
	// Add возвращает созданную транзакцию с присвоенным ID.
	Add(ctx context.Context, tx Transaction) (Transaction, error)
	List(ctx context.Context) ([]Transaction, error)
	// SumByCategory учитывает и переданную сумму будущего расхода.
	SumByCategory(ctx context.Context, category string, additionalAmount float64) (float64, error)
	ReportVersion(ctx context.Context) (int64, error)
	Categories(ctx context.Context, from, to string) ([]string, error)
	SumForPeriod(ctx context.Context, category, from, to string) (float64, error)
}

// InTransaction передаёт оба репозитория в рамках одной транзакции.
type Repositories interface {
	Budgets() BudgetRepository
	Transactions() TransactionRepository
	InTransaction(ctx context.Context, run func(BudgetRepository, TransactionRepository) error) error
}
