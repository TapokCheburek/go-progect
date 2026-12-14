package API

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"Gateway/internal/middleware"
	pb "Gateway/ledger/v1"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type testLedger struct {
	pb.UnimplementedLedgerServiceServer
	mu           sync.Mutex
	budgets      []*pb.Budget
	transactions []*pb.Transaction
	addErr       error
	listErr      error
}

func (s *testLedger) SetBudget(_ context.Context, req *pb.CreateBudgetRequest) (*pb.Budget, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	budget := &pb.Budget{Category: req.Category, Limit: req.Limit}
	s.budgets = append(s.budgets, budget)
	return budget, nil
}

func (s *testLedger) ListBudgets(context.Context, *emptypb.Empty) (*pb.ListBudgetsResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return &pb.ListBudgetsResponse{Budgets: s.budgets}, nil
}

func (s *testLedger) AddTransaction(_ context.Context, req *pb.CreateTransactionRequest) (*pb.Transaction, error) {
	if s.addErr != nil {
		return nil, s.addErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx := &pb.Transaction{
		Id: int64(len(s.transactions) + 1), Amount: req.Amount, Category: req.Category,
		Description: req.Description, Date: req.Date,
	}
	s.transactions = append(s.transactions, tx)
	return tx, nil
}

func (s *testLedger) ListTransactions(context.Context, *emptypb.Empty) (*pb.ListTransactionsResponse, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return &pb.ListTransactionsResponse{Transactions: s.transactions}, nil
}

func newTestAPI(t *testing.T, ledger *testLedger) *httptest.Server {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	pb.RegisterLedgerServiceServer(server, ledger)
	go server.Serve(listener)
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	router := NewAPIRouter(pb.NewLedgerServiceClient(conn))
	api := httptest.NewServer(middleware.Timeout(http.StripPrefix("/api", router), 2*time.Second))
	t.Cleanup(api.Close)
	return api
}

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
		{name: "two_objects", method: http.MethodPost, body: `{"category":"Еда","limit":5000} {}`, wantStatus: http.StatusBadRequest},
	}
	want := BudgetResponse{Category: "Еда", Limit: 5000}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestAPI(t, &testLedger{})
			if tc.method == http.MethodGet {
				budget, err := server.Client().Post(server.URL+"/api/budgets", "application/json", strings.NewReader(`{"category":"Еда","limit":5000}`))
				if err != nil {
					t.Errorf("set budget: %v", err)
					return
				}
				budget.Body.Close()
				assert.Equal(t, http.StatusCreated, budget.StatusCode)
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
			assert.Equal(t, "application/json; charset=utf-8", resp.Header.Get("Content-Type"))

			decoder := json.NewDecoder(resp.Body)
			switch tc.wantStatus {
			case http.StatusBadRequest:
				var got map[string]string
				if err := decoder.Decode(&got); err != nil {
					t.Errorf("decode budget error: %v", err)
					return
				}
				assert.Equal(t, map[string]string{"error": "invalid json"}, got)
			case http.StatusCreated:
				var got BudgetResponse
				if err := decoder.Decode(&got); err != nil {
					t.Errorf("decode created budget: %v", err)
					return
				}
				assert.Equal(t, want, got)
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

func TestTransactionsResponse(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		wantStatus int
		wantTx     TransactionResponse
		addErr     error
		wantError  string
	}{
		{
			name:       "ok",
			body:       `{"amount":75.5,"category":"Обеды","description":"Суп","date":"2026-12-10"}`,
			wantStatus: http.StatusCreated,
			wantTx:     TransactionResponse{ID: 1, Amount: 75.5, Category: "Обеды", Description: "Суп", Date: "2026-12-10"},
		},
		{name: "exceeded", body: `{"amount":101,"category":"Обеды","date":"2026-12-10"}`, wantStatus: http.StatusConflict, addErr: status.Error(codes.FailedPrecondition, "budget exceeded"), wantError: "budget exceeded"},
		{name: "bad_json", body: `{"amount":`, wantStatus: http.StatusBadRequest, wantError: "invalid json"},
		{name: "two_objects", body: `{"amount":1,"category":"Обеды"} {}`, wantStatus: http.StatusBadRequest, wantError: "invalid json"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestAPI(t, &testLedger{addErr: tc.addErr})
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
			assert.Equal(t, "application/json; charset=utf-8", resp.Header.Get("Content-Type"))

			wantList := []TransactionResponse{}
			if tc.wantStatus == http.StatusCreated {
				var created TransactionResponse
				if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
					t.Errorf("decode created transaction: %v", err)
					return
				}
				assert.Equal(t, tc.wantTx, created)
				wantList = append(wantList, tc.wantTx)
			} else {
				var got map[string]string
				if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
					t.Errorf("decode transaction error: %v", err)
					return
				}
				assert.Equal(t, map[string]string{"error": tc.wantError}, got)
			}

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
			assert.Equal(t, wantList, transactions)
		})
	}
}

func TestExportTransactions(t *testing.T) {
	cases := []struct {
		name         string
		transactions []*pb.Transaction
		listErr      error
		wantStatus   int
		wantRows     [][]string
	}{
		{
			name: "ok", wantStatus: http.StatusOK,
			transactions: []*pb.Transaction{
				{Id: 7, Date: "2026-12-14", Category: "Еда", Amount: 75.5, Description: "Чай, \"чёрный\"\nс лимоном"},
				{Id: 4, Date: "2026-12-12", Category: "=1+1", Amount: 12, Description: "+2"},
			},
			wantRows: [][]string{
				{"7", "2026-12-14", "Еда", "75.50", "Чай, \"чёрный\"\nс лимоном"},
				{"4", "2026-12-12", "'=1+1", "12.00", "'+2"},
			},
		},
		{name: "empty", wantStatus: http.StatusOK},
		{
			name: "ledger_error", wantStatus: http.StatusInternalServerError,
			listErr: status.Error(codes.Internal, "database details"),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTestAPI(t, &testLedger{transactions: tc.transactions, listErr: tc.listErr})
			resp, err := server.Client().Get(server.URL + "/api/transactions/export.csv")
			if err != nil {
				t.Errorf("GET export.csv: %v", err)
				return
			}
			defer resp.Body.Close()
			assert.Equal(t, tc.wantStatus, resp.StatusCode)
			if tc.wantStatus != http.StatusOK {
				assert.Equal(t, "application/json; charset=utf-8", resp.Header.Get("Content-Type"))
				assert.Equal(t, "", resp.Header.Get("Content-Disposition"))
				var got map[string]string
				if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
					t.Errorf("decode export error: %v", err)
					return
				}
				assert.Equal(t, map[string]string{"error": "failed to list transactions"}, got)
				return
			}

			assert.Equal(t, "text/csv; charset=utf-8", resp.Header.Get("Content-Type"))
			assert.Equal(t, `attachment; filename="transactions.csv"`, resp.Header.Get("Content-Disposition"))
			rows, err := csv.NewReader(resp.Body).ReadAll()
			if err != nil {
				t.Errorf("read CSV: %v", err)
				return
			}
			header := []string{"id", "date", "category", "amount", "description"}
			assert.Equal(t, append([][]string{header}, tc.wantRows...), rows)
		})
	}
}
