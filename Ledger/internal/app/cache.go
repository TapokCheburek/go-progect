package app

import (
	"context"
	"encoding/json"
	"io"
	"time"

	"Ledger/internal/domain"
)

const budgetsKey = "budgets:all"

func (a *App) SetBudget(ctx context.Context, b domain.Budget) error {
	if err := a.Ledger.SetBudget(ctx, b); err != nil {
		return err
	}
	a.cache.Delete(ctx, budgetsKey)
	return nil
}

func (a *App) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	var budgets []domain.Budget
	if a.cache.Get(ctx, budgetsKey, &budgets) && budgets != nil {
		return budgets, nil
	}
	budgets, err := a.Ledger.ListBudgets(ctx)
	if err != nil {
		return nil, err
	}
	a.cache.Set(ctx, budgetsKey, budgets, 15*time.Second)
	return budgets, nil
}

func (a *App) LoadBudgets(ctx context.Context, r io.Reader) error {
	var budgets []domain.Budget
	if err := json.NewDecoder(r).Decode(&budgets); err != nil {
		return domain.ErrReadJSON
	}
	if err := a.Ledger.SaveBudgets(ctx, budgets); err != nil {
		return err
	}
	a.cache.Delete(ctx, budgetsKey)
	return nil
}

func (a *App) GetReportSummary(ctx context.Context, from, to time.Time) (map[string]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	start, end := from.Format(time.DateOnly), to.Format(time.DateOnly)
	key := "report:summary:" + start + ":" + end
	var summary map[string]float64
	if !a.cache.Get(ctx, key, &summary) || summary == nil {
		var err error
		summary, err = a.Ledger.GetReportSummary(ctx, start, end)
		if err != nil {
			return nil, err
		}
		a.cache.Set(ctx, key, summary, 30*time.Second)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return summary, nil
}
