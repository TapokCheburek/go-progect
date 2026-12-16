package ledger_test

import (
	ledger "Ledger"
	"Ledger/internal/identity"
	"Ledger/ledgertest"
	"errors"
	"testing"
	"time"
)

type inputT = ledger.Transaction
type inputB = ledger.Budget

// Сценарий: валидная транзакция,нулевая или отрицательная сумма, пустая категория
func TestValidateTransaction(t *testing.T) {
	cases := []struct {
		name       string
		inputValue inputT
		want       error
	}{
		{name: "valid", inputValue: inputT{Amount: 1453, Category: "Еда", Description: "Описание", Date: "01.01.2026"},
			want: nil},
		{name: "valid_float", inputValue: inputT{Amount: 1453.60, Category: "Еда", Description: "Описание", Date: "01.01.2026"},
			want: nil},
		{name: "valid_optional_field", inputValue: inputT{Amount: 1453, Category: "Еда"},
			want: nil},
		{name: "zero", inputValue: inputT{Amount: 0, Category: "Еда", Description: "Описание", Date: "01.01.2026"},
			want: ledger.ErrNegativeAmount},
		{name: "negative", inputValue: inputT{Amount: -1, Category: "Еда", Description: "Описание", Date: "01.01.2026"},
			want: ledger.ErrNegativeAmount},
		{name: "nil_category", inputValue: inputT{Amount: 123, Category: "", Description: "Описание", Date: "01.01.2026"},
			want: ledger.ErrNullCategory},
		{name: "no_category", inputValue: inputT{Amount: 123, Description: "Описание", Date: "01.01.2026"},
			want: ledger.ErrNullCategory},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.inputValue.Validate()
			if !errors.Is(got, tc.want) {
				t.Errorf("want Err: %v, got: %v", tc.want, got)
			}
		})
	}
}

// Сценарий: положительный лимит,нулевой лимит или отрицательный, пустая категория
func TestValidateBudhet(t *testing.T) {
	cases := []struct {
		name       string
		inputValue inputB
		want       error
	}{
		{name: "valid", inputValue: inputB{Category: "Еда", Limit: 1256},
			want: nil},
		{name: "valid_float", inputValue: inputB{Category: "Еда", Limit: 1256.50},
			want: nil},
		{name: "zero", inputValue: inputB{Category: "Еда", Limit: 0},
			want: ledger.ErrNegativeLimit},
		{name: "negative", inputValue: inputB{Category: "Еда", Limit: -1},
			want: ledger.ErrNegativeLimit},
		{name: "nil_category", inputValue: inputB{Category: "", Limit: 1000},
			want: ledger.ErrNullCategory},
		{name: "no_category", inputValue: inputB{Limit: 1000},
			want: ledger.ErrNullCategory},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.inputValue.Validate()
			if !errors.Is(got, tc.want) {
				t.Errorf("want Err: %v, got: %v", tc.want, got)
			}
		})
	}
}

// Сценарий:транзакция в пределах лимита, транзакция за пределами лимита, граничное условие
func TestAddTransaction(t *testing.T) {
	cases := []struct {
		name       string
		inputValue inputT
		wantErr    error
		countT     int
	}{
		{name: "valid", inputValue: inputT{Amount: 1453, Category: "Еда"},
			wantErr: nil, countT: 1},
		{name: "add_over", inputValue: inputT{Amount: 5980, Category: "Еда"},
			wantErr: ledger.ErrBudget, countT: 0},
		{name: "add_board", inputValue: inputT{Amount: 5000.0, Category: "Еда"},
			wantErr: nil, countT: 1},
	}
	budget := ledger.Budget{Category: "Еда", Limit: 5000}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := ledgertest.Open(t)
			ctx := identity.WithUserID(t.Context(), "00000000-0000-0000-0000-000000000001")
			if err := svc.SetBudget(ctx, budget); err != nil {
				t.Errorf("set budget: %v", err)
				return
			}

			_, got := svc.AddTransaction(ctx, tc.inputValue)
			transactions, err := svc.ListTransactions(ctx)
			if err != nil {
				t.Errorf("list transactions: %v", err)
				return
			}
			gotT := len(transactions)

			if gotT != tc.countT {
				t.Errorf("count transactions: %v, got: %v", tc.countT, gotT)
			}
			if !errors.Is(got, tc.wantErr) {
				t.Errorf("want Err: %v, got: %v", tc.wantErr, got)
			}
		})
	}
}

func TestReportAfterTransaction(t *testing.T) {
	svc := ledgertest.Open(t)
	ctx := identity.WithUserID(t.Context(), "00000000-0000-0000-0000-000000000001")
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	if err := svc.SetBudget(ctx, ledger.Budget{Category: "Еда", Limit: 100}); err != nil {
		t.Fatal(err)
	}
	checkReport := func(want float64) {
		t.Helper()
		report, err := svc.GetReportSummary(ctx, day, day)
		if err != nil {
			t.Fatal(err)
		}
		if report["Еда"] != want {
			t.Errorf("сумма расходов = %v, ожидалось %v", report["Еда"], want)
		}
	}

	checkReport(0)
	tx := ledger.Transaction{Category: "Еда", Amount: 40, Date: day.Format(time.DateOnly)}
	if _, err := svc.AddTransaction(ctx, tx); err != nil {
		t.Fatal(err)
	}
	checkReport(40)
	// Вторая запись пакета превышает лимит.
	if _, err := svc.ImportTransactions(ctx, []ledger.Transaction{tx, tx}, 2); err != nil {
		t.Fatal(err)
	}
	checkReport(80)
}
