package app

import (
	"context"
	"encoding/json"
	"expvar"
	"fmt"
	"io"
	"log"
	"time"

	"Ledger/internal/cache"
	"Ledger/internal/domain"
)

var cacheReads = expvar.NewMap("ledger_cache_reads_total")

func (a *App) readCache(ctx context.Context, name, key string, dest any) cache.ReadResult {
	result, err := a.cache.Get(ctx, key, dest)
	if result == cache.Disabled {
		return result
	}
	// Счётчики общие для процесса. В метках нет ID пользователя, дат и версий.
	label := name + "." + string(result)
	cacheReads.Add(label, 1)
	total := cacheReads.Get(label)
	if err != nil {
		log.Printf("Ledger: cache=%s result=%s total=%s error_type=%T", name, result, total, err)
	} else {
		log.Printf("Ledger: cache=%s result=%s total=%s", name, result, total)
	}
	return result
}

func (a *App) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	if a.cache == nil {
		return a.Ledger.ListBudgets(ctx)
	}
	version, err := a.Ledger.BudgetVersion(ctx)
	if err != nil {
		return nil, err
	}
	// Запоздавший Set сохранит старый список только под прочитанной версией.
	key := fmt.Sprintf("budgets:all:v%d", version)
	var budgets []domain.Budget
	result := a.readCache(ctx, "budgets", key, &budgets)
	switch result {
	case cache.Hit:
		return budgets, nil
	case cache.Canceled:
		return nil, ctx.Err()
	}
	budgets, err = a.Ledger.ListBudgets(ctx)
	if err != nil {
		return nil, err
	}
	if result == cache.Miss {
		a.cache.Set(ctx, key, budgets, 15*time.Second)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return budgets, nil
}

func (a *App) LoadBudgets(ctx context.Context, r io.Reader) error {
	var budgets []domain.Budget
	if err := json.NewDecoder(r).Decode(&budgets); err != nil {
		return domain.ErrReadJSON
	}
	return a.Ledger.SaveBudgets(ctx, budgets)
}

func (a *App) GetReportSummary(ctx context.Context, from, to time.Time) (map[string]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	start, end := from.Format(time.DateOnly), to.Format(time.DateOnly)
	if a.cache == nil {
		return a.Ledger.GetReportSummary(ctx, start, end)
	}
	version, err := a.Ledger.ReportVersion(ctx)
	if err != nil {
		return nil, err
	}
	// Даже если во время расчёта появится расход, результат останется под старым ключом.
	key := fmt.Sprintf("report:summary:v%d:%s:%s", version, start, end)
	var summary map[string]float64
	result := a.readCache(ctx, "report", key, &summary)
	switch result {
	case cache.Hit:
		return summary, nil
	case cache.Canceled:
		return nil, ctx.Err()
	}
	summary, err = a.Ledger.GetReportSummary(ctx, start, end)
	if err != nil {
		return nil, err
	}
	if result == cache.Miss {
		a.cache.Set(ctx, key, summary, 30*time.Second)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return summary, nil
}
