package ledger_test

import (
	ledger "Ledger"
	"Ledger/ledgertest"
	"errors"
	"testing"
)

type inputT struct {
	Amount      float64
	Category    string
	Description string
	Date        string
}

type inputB struct {
	Category string
	Limit    float64
}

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
			transaction := ledger.NewTransaction(tc.inputValue.Amount, tc.inputValue.Category, tc.inputValue.Description, tc.inputValue.Date)

			got := transaction.Validate()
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
			budget := ledger.NewBudget(tc.inputValue.Category, tc.inputValue.Limit)

			got := budget.Validate()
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
	budget := ledger.NewBudget("Еда", 5000)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ledgertest.Open(t)
			if err := ledger.SetBudget(budget); err != nil {
				t.Errorf("set budget: %v", err)
				return
			}

			transaction := ledger.NewTransaction(tc.inputValue.Amount, tc.inputValue.Category, tc.inputValue.Description, tc.inputValue.Date)

			got := ledger.AddTransaction(transaction)
			transactions, err := ledger.ListTransactions()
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
