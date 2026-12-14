package API

import pb "Gateway/ledger/v1"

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

func (r CreateTransactionRequest) ToProto() *pb.CreateTransactionRequest {
	return &pb.CreateTransactionRequest{
		Amount:      r.Amount,
		Category:    r.Category,
		Description: r.Description,
		Date:        r.Date,
	}
}

func NewTransactionResponse(t *pb.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          int(t.Id),
		Amount:      t.Amount,
		Category:    t.Category,
		Description: t.Description,
		Date:        t.Date,
	}
}

func NewTransactionResponses(ts []*pb.Transaction) []TransactionResponse {
	res := make([]TransactionResponse, 0, len(ts))
	for _, t := range ts {
		res = append(res, NewTransactionResponse(t))
	}
	return res
}

func NewBulkTransactionResponse(summary *pb.ImportTransactionsResponse) BulkTransactionResponse {
	response := BulkTransactionResponse{
		Accepted: int(summary.Accepted),
		Rejected: int(summary.Rejected),
		Errors:   make([]TransactionImportError, 0, len(summary.Errors)),
	}
	for _, result := range summary.Errors {
		response.Errors = append(response.Errors, TransactionImportError{Index: int(result.Index), Error: result.Error})
	}
	return response
}

func (r CreateBudgetRequest) ToProto() *pb.CreateBudgetRequest {
	return &pb.CreateBudgetRequest{Category: r.Category, Limit: r.Limit}
}

func NewBudgetResponse(t *pb.Budget) BudgetResponse {
	return BudgetResponse{
		Category: t.Category,
		Limit:    t.Limit,
	}
}
