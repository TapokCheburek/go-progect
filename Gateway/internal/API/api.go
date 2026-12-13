package API

import ledger "Ledger"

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

type TransactionImportError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type BulkTransactionResponse struct {
	Accepted int                      `json:"accepted"`
	Rejected int                      `json:"rejected"`
	Errors   []TransactionImportError `json:"errors"`
}

type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

func (r CreateTransactionRequest) ToTransaction() ledger.Transaction {
	return ledger.Transaction{
		Amount:      r.Amount,
		Category:    r.Category,
		Description: r.Description,
		Date:        r.Date,
	}
}

// домен -> DTO
func NewTransactionResponse(t ledger.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          t.ID,
		Amount:      t.Amount,
		Category:    t.Category,
		Description: t.Description,
		Date:        t.Date,
	}
}

// срез доменных моделей -> срез DTO
func NewTransactionResponses(ts []ledger.Transaction) []TransactionResponse {
	res := make([]TransactionResponse, 0, len(ts))
	for _, t := range ts {
		res = append(res, NewTransactionResponse(t))
	}
	return res
}

func NewBulkTransactionResponse(summary ledger.ImportSummary) BulkTransactionResponse {
	response := BulkTransactionResponse{
		Accepted: summary.Accepted,
		Rejected: summary.Rejected,
		Errors:   make([]TransactionImportError, 0, len(summary.Errors)),
	}
	for _, result := range summary.Errors {
		var message string
		switch result.Err {
		case ledger.ErrNegativeAmount:
			message = "invalid amount"
		case ledger.ErrNullCategory:
			message = "invalid category"
		case ledger.ErrInvalidDate:
			message = "invalid date"
		case ledger.ErrBudget:
			message = "budget exceeded"
		default:
			message = "failed to save transaction"
		}
		response.Errors = append(response.Errors, TransactionImportError{Index: result.Index, Error: message})
	}
	return response
}

func (r CreateBudgetRequest) ToBudget() ledger.Budget {
	return ledger.Budget{Category: r.Category, Limit: r.Limit}
}

func NewBudgetResponse(t ledger.Budget) BudgetResponse {
	return BudgetResponse{
		Category: t.Category,
		Limit:    t.Limit,
	}
}
