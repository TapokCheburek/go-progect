package API

import "Ledger/internal"

type CreateTransactionRequest struct {
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type TransactionResponse struct {
	ID          int     `json:"id"`
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

func (r CreateTransactionRequest) ToTransaction() internal.Transaction {
	return internal.NewTransaction(r.Amount, r.Category, r.Description, r.Date)
}

// домен -> DTO
func NewTransactionResponse(t internal.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          t.Id(),
		Amount:      t.Amount(),
		Category:    t.Category(),
		Description: t.Description(),
		Date:        t.Date(),
	}
}

// срез доменных моделей -> срез DTO
func NewTransactionResponses(ts []internal.Transaction) []TransactionResponse {
	res := make([]TransactionResponse, 0, len(ts))
	for _, t := range ts {
		res = append(res, NewTransactionResponse(t))
	}
	return res
}

func (r CreateBudgetRequest) ToBudget() internal.Budget {
	return internal.NewBudget(r.Category, r.Limit)
}

func NewBudgetResponse(t internal.Budget) BudgetResponse {
	return BudgetResponse{
		Category: t.Category(),
		Limit:    t.Limit(),
	}
}
