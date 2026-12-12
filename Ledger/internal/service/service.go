package service

import (
	"context"
	"errors"
	"time"

	"Ledger/internal/domain"
)

type Service interface {
	SetBudget(ctx context.Context, budget domain.Budget) error
	ListBudgets(ctx context.Context) ([]domain.Budget, error)
	AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error)
	ListTransactions(ctx context.Context) ([]domain.Transaction, error)
}

type Ledger struct {
	repos domain.Repositories
}

func New(repos domain.Repositories) *Ledger {
	return &Ledger{repos: repos}
}

func (s *Ledger) SetBudget(ctx context.Context, budget domain.Budget) error {
	if err := budget.Validate(); err != nil {
		return err
	}
	return s.repos.Budgets().Save(ctx, budget)
}

func (s *Ledger) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	return s.repos.Budgets().List(ctx)
}

func (s *Ledger) AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if err := tx.Validate(); err != nil {
		return domain.Transaction{}, err
	}
	date, err := tx.ParsedDate()
	if err != nil {
		return domain.Transaction{}, err
	}

	tx.ID = 0
	tx.Date = date.Format(time.DateOnly)
	var created domain.Transaction
	err = s.repos.InTransaction(ctx, func(budgets domain.BudgetRepository, expenses domain.TransactionRepository) error {
		budget, found, err := budgets.GetByCategory(ctx, tx.Category)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrBudget
		}
		total, err := expenses.SumByCategory(ctx, tx.Category, tx.Amount)
		if err != nil {
			return err
		}
		if total > budget.Limit {
			return domain.ErrBudget
		}
		created, err = expenses.Add(ctx, tx)
		return err
	})
	if err != nil {
		return domain.Transaction{}, err
	}
	return created, nil
}

func (s *Ledger) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	return s.repos.Transactions().List(ctx)
}

func (s *Ledger) SaveBudgets(ctx context.Context, items []domain.Budget) error {
	return s.repos.InTransaction(ctx, func(budgets domain.BudgetRepository, _ domain.TransactionRepository) error {
		for _, budget := range items {
			if err := budget.Validate(); err != nil {
				return err
			}
			if err := budgets.Save(ctx, budget); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Ledger) GetReportSummary(ctx context.Context, from, to string) (map[string]float64, error) {
	if from > to {
		return nil, errors.New("начало отчётного периода позже окончания")
	}
	return s.repos.Transactions().SummaryByCategory(ctx, from, to)
}
