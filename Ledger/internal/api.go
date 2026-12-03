package internal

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

func (r CreateTransactionRequest) ToTransaction() Transaction {
	return NewTransaction(r.Amount, r.Category, r.Description, r.Date)
}

// домен -> DTO
func NewTransactionResponse(t Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          t.id,
		Amount:      t.amount,
		Category:    t.category,
		Description: t.description,
		Date:        t.date,
	}
}

// срез доменных моделей -> срез DTO
func NewTransactionResponses(ts []Transaction) []TransactionResponse {
	res := make([]TransactionResponse, 0, len(ts))
	for _, t := range ts {
		res = append(res, NewTransactionResponse(t))
	}
	return res
}

func (r CreateBudgetRequest) ToBudget() Budget {
	return NewBudget(r.Category, r.Limit)
}

func NewBudgetResponse(t Budget) BudgetResponse {
	return BudgetResponse{
		Category: t.category,
		Limit:    t.limit,
	}
}
