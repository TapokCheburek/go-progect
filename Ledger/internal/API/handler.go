package API

import (
	"Ledger/internal"
	"encoding/json"
	"errors"
	"net/http"
)

func NewAPIRouter() http.Handler {
	api := http.NewServeMux()

	// транзакции
	api.HandleFunc("POST /transactions", createTransaction)
	api.HandleFunc("GET /transactions", listTransactions)
	//api.HandleFunc("GET /transactions/{id}", getTransaction)
	//api.HandleFunc("PUT /transactions/{id}", updateTransaction)
	//api.HandleFunc("DELETE /transactions/{id}", deleteTransaction)

	// бюджеты
	api.HandleFunc("GET /budgets", listBudgets)
	api.HandleFunc("POST /budgets", createBudgetRequest)
	//api.HandleFunc("GET /budgets/{id}", getBudget)
	//api.HandleFunc("PUT /budgets/{id}", updateBudget)
	//api.HandleFunc("DELETE /budgets/{id}", deleteBudget)

	return api
}

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "not implemented", http.StatusNotImplemented)
}

func createTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	tx := req.ToTransaction()
	if err := tx.Validate(); err != nil {
		if errors.Is(err, internal.ErrNegativeAmount) {
			http.Error(w, "invalid amount", http.StatusBadRequest)
		} else if errors.Is(err, internal.ErrNullCategory) {
			http.Error(w, "invalid category", http.StatusBadRequest)
		} else {
			http.Error(w, "invalid transaction", http.StatusInternalServerError)
		}
		return
	}
	if err := internal.AddTransaction(tx); err != nil {
		if errors.Is(err, internal.ErrBudget) {
			http.Error(w, "budget exceeded", http.StatusConflict)
		} else {
			http.Error(w, "invalid transaction", http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(NewTransactionResponse(tx))
}

func listTransactions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(NewTransactionResponses(internal.ListTransactions()))
}

func updateTransaction(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func deleteTransaction(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }

func getTransaction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id") // параметр из пути
	w.Write([]byte("transaction " + id))
}

func listBudgets(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	budgets := internal.ListBudgets()
	response := make(map[string]BudgetResponse, len(budgets))
	for category, budget := range budgets {
		response[category] = NewBudgetResponse(budget)
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

func createBudgetRequest(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	budget := req.ToBudget()
	if err := budget.Validate(); err != nil {
		if errors.Is(err, internal.ErrNegativeAmount) {
			http.Error(w, "invalid amount", http.StatusBadRequest)
		} else if errors.Is(err, internal.ErrNullCategory) {
			http.Error(w, "invalid category", http.StatusBadRequest)
		}
		return
	}
	internal.SetBudget(budget)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(NewBudgetResponse(budget))
}

func getBudget(w http.ResponseWriter, r *http.Request)    { notImplemented(w, r) }
func updateBudget(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func deleteBudget(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
