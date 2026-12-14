package API

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"Gateway/internal/middleware"
	pb "Gateway/ledger/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type handler struct {
	client pb.LedgerServiceClient
}

func NewAPIRouter(client pb.LedgerServiceClient) http.Handler {
	h := handler{client: client}
	api := http.NewServeMux()

	// транзакции
	api.HandleFunc("POST /transactions", h.createTransaction)
	api.HandleFunc("POST /transactions/bulk", h.importTransactions)
	api.HandleFunc("GET /transactions", h.listTransactions)
	api.HandleFunc("GET /transactions/export.csv", h.exportTransactions)
	//api.HandleFunc("GET /transactions/{id}", getTransaction)
	//api.HandleFunc("PUT /transactions/{id}", updateTransaction)
	//api.HandleFunc("DELETE /transactions/{id}", deleteTransaction)

	// бюджеты
	api.HandleFunc("GET /budgets", h.listBudgets)
	api.HandleFunc("POST /budgets", h.createBudgetRequest)
	//api.HandleFunc("GET /budgets/{id}", getBudget)
	//api.HandleFunc("PUT /budgets/{id}", updateBudget)
	//api.HandleFunc("DELETE /budgets/{id}", deleteBudget)

	api.HandleFunc("GET /reports/summary", h.reportSummary)
	return api
}

func writeRPCError(w http.ResponseWriter, err error, fallback string) {
	code, message := http.StatusInternalServerError, fallback
	rpcStatus := status.Convert(err)
	switch rpcStatus.Code() {
	case codes.InvalidArgument:
		code, message = http.StatusBadRequest, rpcStatus.Message()
	case codes.AlreadyExists:
		code, message = http.StatusConflict, rpcStatus.Message()
	case codes.Unauthenticated:
		code, message = http.StatusUnauthorized, rpcStatus.Message()
	case codes.FailedPrecondition, codes.Aborted:
		code, message = http.StatusConflict, "budget exceeded"
	case codes.DeadlineExceeded, codes.Canceled:
		middleware.WriteTimeout(w)
		return
	}
	middleware.WriteError(w, code, message)
}

func decodeJSON(body io.Reader, dst any) bool {
	decoder := json.NewDecoder(body)
	return decoder.Decode(dst) == nil && decoder.Decode(&struct{}{}) == io.EOF
}

func (h handler) reportSummary(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	summary, err := h.client.GetReportSummary(r.Context(), &pb.ReportSummaryRequest{
		From: query.Get("from"), To: query.Get("to"),
	})
	if err != nil {
		writeRPCError(w, err, "failed to get report summary")
		return
	}
	totals := summary.GetTotals()
	if totals == nil {
		totals = map[string]float64{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(totals)
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	middleware.WriteError(w, http.StatusNotImplemented, "not implemented")
}

func (h handler) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req *CreateTransactionRequest
	if !decodeJSON(r.Body, &req) || req == nil {
		middleware.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	tx, err := h.client.AddTransaction(r.Context(), req.ToProto())
	if err != nil {
		writeRPCError(w, err, "failed to save transaction")
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(NewTransactionResponse(tx))
}

func (h handler) importTransactions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	var workers int
	query := r.URL.Query()
	if query.Has("workers") {
		var err error
		workers, err = strconv.Atoi(query.Get("workers"))
		if err != nil || workers <= 0 {
			middleware.WriteError(w, http.StatusBadRequest, "workers must be a positive integer")
			return
		}
	}

	var requests []CreateTransactionRequest
	if !decodeJSON(r.Body, &requests) || requests == nil {
		middleware.WriteError(w, http.StatusBadRequest, "expected a JSON array of transactions")
		return
	}
	transactions := make([]*pb.CreateTransactionRequest, len(requests))
	for i, req := range requests {
		transactions[i] = req.ToProto()
	}

	results, err := h.client.ImportTransactions(r.Context(), &pb.ImportTransactionsRequest{
		Transactions: transactions, Workers: int64(workers),
	})
	if err != nil {
		writeRPCError(w, err, "failed to import transactions")
		return
	}
	json.NewEncoder(w).Encode(NewBulkTransactionResponse(results))
}

func (h handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	transactions, err := h.client.ListTransactions(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeRPCError(w, err, "failed to list transactions")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(NewTransactionResponses(transactions.GetTransactions()))
}

func updateTransaction(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func deleteTransaction(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }

func getTransaction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id") // параметр из пути
	w.Write([]byte("transaction " + id))
}

func (h handler) listBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := h.client.ListBudgets(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeRPCError(w, err, "failed to list budgets")
		return
	}
	response := make(map[string]BudgetResponse, len(budgets.GetBudgets()))
	for _, budget := range budgets.GetBudgets() {
		response[budget.Category] = NewBudgetResponse(budget)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

func (h handler) createBudgetRequest(w http.ResponseWriter, r *http.Request) {
	var req *CreateBudgetRequest
	if !decodeJSON(r.Body, &req) || req == nil {
		middleware.WriteError(w, http.StatusBadRequest, "invalid json")
		return
	}
	budget, err := h.client.SetBudget(r.Context(), req.ToProto())
	if err != nil {
		writeRPCError(w, err, "failed to save budget")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(NewBudgetResponse(budget))
}

func getBudget(w http.ResponseWriter, r *http.Request)    { notImplemented(w, r) }
func updateBudget(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func deleteBudget(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
