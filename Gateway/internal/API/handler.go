package API

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"Gateway/internal/middleware"
	ledger "Ledger"
)

type handler struct {
	service ledger.Service
}

func NewAPIRouter(svc ledger.Service) http.Handler {
	h := handler{service: svc}
	api := http.NewServeMux()

	// транзакции
	api.HandleFunc("POST /transactions", h.createTransaction)
	api.HandleFunc("POST /transactions/bulk", h.importTransactions)
	api.HandleFunc("GET /transactions", h.listTransactions)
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

func (h handler) reportSummary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	query := r.URL.Query()
	from, fromErr := time.Parse(time.DateOnly, query.Get("from"))
	to, toErr := time.Parse(time.DateOnly, query.Get("to"))
	if fromErr != nil || toErr != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "from and to must be dates in YYYY-MM-DD format"})
		return
	}
	if from.After(to) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "from must not be after to"})
		return
	}

	summary, err := h.service.GetReportSummary(r.Context(), from, to)
	if r.Context().Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		middleware.WriteTimeout(w)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to get report summary"})
		return
	}
	json.NewEncoder(w).Encode(summary)
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "not implemented", http.StatusNotImplemented)
}

func (h handler) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	tx, err := h.service.AddTransaction(r.Context(), req.ToTransaction())
	if err != nil {
		if errors.Is(err, ledger.ErrNegativeAmount) {
			http.Error(w, "invalid amount", http.StatusBadRequest)
		} else if errors.Is(err, ledger.ErrNullCategory) {
			http.Error(w, "invalid category", http.StatusBadRequest)
		} else if errors.Is(err, ledger.ErrInvalidDate) {
			http.Error(w, "invalid date", http.StatusBadRequest)
		} else if errors.Is(err, ledger.ErrBudget) {
			http.Error(w, "budget exceeded", http.StatusConflict)
		} else {
			http.Error(w, "failed to save transaction", http.StatusInternalServerError)
		}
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
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "workers must be a positive integer"})
			return
		}
	}

	var requests []CreateTransactionRequest
	decoder := json.NewDecoder(r.Body)
	if decoder.Decode(&requests) != nil || requests == nil || decoder.Decode(&struct{}{}) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "expected a JSON array of transactions"})
		return
	}
	transactions := make([]ledger.Transaction, len(requests))
	for i, req := range requests {
		transactions[i] = req.ToTransaction()
	}

	results, err := h.service.ImportTransactions(r.Context(), transactions, workers)
	if r.Context().Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		middleware.WriteTimeout(w)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to import transactions"})
		return
	}
	json.NewEncoder(w).Encode(NewBulkTransactionResponse(results))
}

func (h handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	transactions, err := h.service.ListTransactions(r.Context())
	if err != nil {
		http.Error(w, "failed to list transactions", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(NewTransactionResponses(transactions))
}

func updateTransaction(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func deleteTransaction(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }

func getTransaction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id") // параметр из пути
	w.Write([]byte("transaction " + id))
}

func (h handler) listBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := h.service.ListBudgets(r.Context())
	if err != nil {
		http.Error(w, "failed to list budgets", http.StatusInternalServerError)
		return
	}
	response := make(map[string]BudgetResponse, len(budgets))
	for _, budget := range budgets {
		response[budget.Category] = NewBudgetResponse(budget)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

func (h handler) createBudgetRequest(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	budget := req.ToBudget()
	if err := h.service.SetBudget(r.Context(), budget); err != nil {
		if errors.Is(err, ledger.ErrNegativeLimit) {
			http.Error(w, "invalid limit", http.StatusBadRequest)
		} else if errors.Is(err, ledger.ErrNullCategory) {
			http.Error(w, "invalid category", http.StatusBadRequest)
		} else {
			http.Error(w, "failed to save budget", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(NewBudgetResponse(budget))
}

func getBudget(w http.ResponseWriter, r *http.Request)    { notImplemented(w, r) }
func updateBudget(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func deleteBudget(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
