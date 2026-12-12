package API

import (
	ledger "Ledger"
	"Ledger/ledgertest"
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/assert"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Cценарий:валидный JSON,в выдаче есть бюджет, невалидный JSON
func TestNewBudgetResponse(t *testing.T) {
	cases := []struct {
		name       string
		method     string
		body       string
		wantStatus int
	}{
		{name: "create_budget", method: http.MethodPost, body: `{"category":"Еда","limit":5000}`, wantStatus: http.StatusCreated},
		{name: "list_created_budget", method: http.MethodGet, wantStatus: http.StatusOK},
		{name: "invalid_json", method: http.MethodPost, body: `{"category":`, wantStatus: http.StatusBadRequest},
	}
	want := BudgetResponse{Category: "Еда", Limit: 5000}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := ledgertest.Open(t)
			server := httptest.NewServer(http.StripPrefix("/api", NewAPIRouter(svc)))
			t.Cleanup(server.Close)
			if tc.method == http.MethodGet {
				if err := svc.SetBudget(t.Context(), ledger.Budget{Category: want.Category, Limit: want.Limit}); err != nil {
					t.Errorf("set budget: %v", err)
					return
				}
			}

			req, err := http.NewRequestWithContext(t.Context(), tc.method, server.URL+"/api/budgets", strings.NewReader(tc.body))
			if err != nil {
				t.Errorf("create request: %v", err)
				return
			}
			if tc.method == http.MethodPost {
				req.Header.Set("Content-Type", "application/json")
			}
			resp, err := server.Client().Do(req)
			if err != nil {
				t.Errorf("send request: %v", err)
				return
			}
			defer resp.Body.Close()

			assert.Equal(t, tc.wantStatus, resp.StatusCode)
			if tc.wantStatus == http.StatusBadRequest {
				return
			}
			assert.Equal(t, "application/json; charset=utf-8", resp.Header.Get("Content-Type"))

			decoder := json.NewDecoder(resp.Body)
			switch tc.wantStatus {
			case http.StatusCreated:
				var got BudgetResponse
				if err := decoder.Decode(&got); err != nil {
					t.Errorf("decode created budget: %v", err)
					return
				}
				assert.Equal(t, want, got)
				budgets, err := svc.ListBudgets(t.Context())
				if err != nil {
					t.Errorf("list budgets: %v", err)
					return
				}
				assert.Equal(t, []ledger.Budget{{Category: want.Category, Limit: want.Limit}}, budgets)
			case http.StatusOK:
				var budgets map[string]BudgetResponse
				if err := decoder.Decode(&budgets); err != nil {
					t.Errorf("decode budget list: %v", err)
					return
				}
				assert.Equal(t, want, budgets[want.Category])
			}
		})
	}
}

// Cценарий: POST /api/transactions -> GET /api/transactions,транзакцию, которая превышает бюджет;
// некорректный JSON
func TestTransactionsResponse(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		wantStatus int
		wantTx     TransactionResponse
		wantError  error
	}{
		{
			name:       "ok",
			body:       `{"amount":75.5,"category":"Обеды","description":"Суп","date":"2026-12-10"}`,
			wantStatus: http.StatusCreated,
			wantTx:     TransactionResponse{ID: 1, Amount: 75.5, Category: "Обеды", Description: "Суп", Date: "2026-12-10"},
		},
		{name: "exceeded", body: `{"amount":101,"category":"Обеды","date":"2026-12-10"}`, wantStatus: http.StatusConflict, wantError: ledger.ErrBudget},
		{name: "bad_json", body: `{"amount":`, wantStatus: http.StatusBadRequest, wantError: io.ErrUnexpectedEOF},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := ledgertest.Open(t)
			server := httptest.NewServer(http.StripPrefix("/api", NewAPIRouter(svc)))
			t.Cleanup(server.Close)
			client := server.Client()
			transactionsURL := server.URL + "/api/transactions"

			budget, err := client.Post(server.URL+"/api/budgets", "application/json", strings.NewReader(`{"category":"Обеды","limit":100}`))
			if err != nil {
				t.Errorf("POST /api/budgets: %v", err)
				return
			}
			budget.Body.Close()
			if !assert.Equal(t, http.StatusCreated, budget.StatusCode) {
				return
			}

			resp, err := client.Post(transactionsURL, "application/json", strings.NewReader(tc.body))
			if err != nil {
				t.Errorf("POST /api/transactions: %v", err)
				return
			}
			defer resp.Body.Close()
			assert.Equal(t, tc.wantStatus, resp.StatusCode)

			if tc.wantError != nil {
				transactions, err := svc.ListTransactions(t.Context())
				if err != nil {
					t.Errorf("list transactions: %v", err)
					return
				}
				if !assert.Equal(t, 0, len(transactions)) {
					return
				}
				var input CreateTransactionRequest
				gotErr := json.NewDecoder(strings.NewReader(tc.body)).Decode(&input)
				if gotErr == nil {
					_, gotErr = svc.AddTransaction(t.Context(), input.ToTransaction())
				}
				if !errors.Is(gotErr, tc.wantError) {
					t.Errorf("got error %v, want %v", gotErr, tc.wantError)
				}
				return
			}

			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Errorf("read transaction response: %v", err)
				return
			}

			var created TransactionResponse
			if err := json.Unmarshal(body, &created); err != nil {
				t.Errorf("decode created transaction: %v", err)
				return
			}
			assert.Equal(t, tc.wantTx, created)

			list, err := client.Get(transactionsURL)
			if err != nil {
				t.Errorf("GET /api/transactions: %v", err)
				return
			}
			defer list.Body.Close()
			assert.Equal(t, http.StatusOK, list.StatusCode)
			var transactions []TransactionResponse
			if err := json.NewDecoder(list.Body).Decode(&transactions); err != nil {
				t.Errorf("decode transaction list: %v", err)
				return
			}
			assert.Equal(t, []TransactionResponse{tc.wantTx}, transactions)
		})
	}
}
