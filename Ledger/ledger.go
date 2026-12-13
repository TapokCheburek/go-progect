package ledger

import (
	"context"
	"io"
	"time"

	"Ledger/internal/app"
	"Ledger/internal/domain"
	"Ledger/internal/service"
)

type Budget = domain.Budget
type Transaction = domain.Transaction
type ImportResult = service.ImportResult
type ImportSummary = service.ImportSummary

type Service interface {
	service.Service
	LoadBudgets(ctx context.Context, r io.Reader) error
	GetReportSummary(ctx context.Context, from, to time.Time) (map[string]float64, error)
}

var (
	ErrNegativeAmount = domain.ErrNegativeAmount
	ErrNullCategory   = domain.ErrNullCategory
	ErrBudget         = domain.ErrBudget
	ErrNegativeLimit  = domain.ErrNegativeLimit
	ErrInvalidDate    = domain.ErrInvalidDate
	ErrReadJSON       = domain.ErrReadJSON
)

func NewService(ctx context.Context) (Service, func(), error) {
	instance, err := app.Open(ctx)
	if err != nil {
		return nil, nil, err
	}
	return instance, instance.Reset, nil
}
