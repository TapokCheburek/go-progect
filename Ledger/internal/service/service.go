package service

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"Ledger/internal/domain"
)

type Service interface {
	SetBudget(ctx context.Context, budget domain.Budget) error
	ListBudgets(ctx context.Context) ([]domain.Budget, error)
	AddTransaction(ctx context.Context, tx domain.Transaction) (domain.Transaction, error)
	ImportTransactions(ctx context.Context, transactions []domain.Transaction, workers int) (ImportSummary, error)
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

func (s *Ledger) BudgetVersion(ctx context.Context) (int64, error) {
	return s.repos.Budgets().BudgetVersion(ctx)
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

func (s *Ledger) ReportVersion(ctx context.Context) (int64, error) {
	return s.repos.Transactions().ReportVersion(ctx)
}

func (s *Ledger) GetReportSummary(ctx context.Context, from, to string) (map[string]float64, error) {
	if from > to {
		return nil, errors.New("начало отчётного периода позже окончания")
	}

	ctx, cancel := context.WithCancelCause(ctx)
	heartbeatDone := make(chan struct{})
	go reportHeartbeat(ctx, heartbeatDone)
	defer func() {
		cause := context.Cause(ctx)
		cancel(nil)
		<-heartbeatDone
		if errors.Is(cause, context.DeadlineExceeded) || errors.Is(cause, context.Canceled) {
			log.Printf("Расчёт отчёта прерван по ctx.Done() (%v), тикер остановлен", cause)
		}
	}()

	expenses := s.repos.Transactions()
	categories, err := expenses.Categories(ctx, from, to)
	if err != nil {
		return nil, err
	}

	sums := make([]float64, len(categories))
	var wg sync.WaitGroup
	for i, category := range categories {
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			if ctx.Err() != nil {
				return
			}
			sum, err := expenses.SumForPeriod(ctx, category, from, to)
			if err != nil {
				cancel(err)
				return
			}
			sums[i] = sum
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}

	summary := make(map[string]float64, len(categories))
	for i, category := range categories {
		summary[category] = sums[i]
	}
	return summary, nil
}

func reportHeartbeat(ctx context.Context, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() == nil {
				log.Print("Идёт расчёт отчёта")
			}
		}
	}
}
