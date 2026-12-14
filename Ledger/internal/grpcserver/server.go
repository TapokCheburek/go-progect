package grpcserver

import (
	"context"
	"errors"
	"log"
	"math"
	"time"

	ledger "Ledger"
	pb "Ledger/ledger/v1"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Server struct {
	pb.UnimplementedLedgerServiceServer
	service ledger.Service
}

func New(svc ledger.Service) *Server {
	return &Server{service: svc}
}

// Protobuf допускает NaN и бесконечность. Нулевую сумму сервис отклонит
// и при одиночной записи, и для отдельного элемента пакетного импорта.
func finiteAmount(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return value
}

func transactionFromRequest(req *pb.CreateTransactionRequest) ledger.Transaction {
	return ledger.Transaction{
		Amount:      finiteAmount(req.GetAmount()),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        req.GetDate(),
	}
}

func (s *Server) AddTransaction(ctx context.Context, req *pb.CreateTransactionRequest) (*pb.Transaction, error) {
	tx, err := s.service.AddTransaction(ctx, transactionFromRequest(req))
	if err != nil {
		return nil, rpcError(err)
	}
	return transactionResponse(tx), nil
}

func (s *Server) ImportTransactions(ctx context.Context, req *pb.ImportTransactionsRequest) (*pb.ImportTransactionsResponse, error) {
	if req.GetWorkers() < 0 {
		return nil, status.Error(codes.InvalidArgument, "workers must be a positive integer")
	}
	transactions := make([]ledger.Transaction, len(req.GetTransactions()))
	for i, item := range req.GetTransactions() {
		transactions[i] = transactionFromRequest(item)
	}
	summary, err := s.service.ImportTransactions(ctx, transactions, int(req.GetWorkers()))
	if err != nil {
		return nil, rpcError(err)
	}
	response := &pb.ImportTransactionsResponse{
		Accepted: int64(summary.Accepted),
		Rejected: int64(summary.Rejected),
	}
	for _, item := range summary.Errors {
		failure := status.Convert(rpcError(item.Err))
		message := failure.Message()
		if failure.Code() == codes.Internal {
			message = "failed to save transaction"
		}
		response.Errors = append(response.Errors, &pb.TransactionImportError{
			Index: int64(item.Index), Error: message,
		})
	}
	return response, nil
}

func (s *Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*pb.ListTransactionsResponse, error) {
	transactions, err := s.service.ListTransactions(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	result := make([]*pb.Transaction, len(transactions))
	for i, tx := range transactions {
		result[i] = transactionResponse(tx)
	}
	return &pb.ListTransactionsResponse{Transactions: result}, nil
}

func transactionResponse(tx ledger.Transaction) *pb.Transaction {
	return &pb.Transaction{
		Id:          int64(tx.ID),
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
	}
}

func (s *Server) SetBudget(ctx context.Context, req *pb.CreateBudgetRequest) (*pb.Budget, error) {
	budget := ledger.Budget{Category: req.GetCategory(), Limit: finiteAmount(req.GetLimit())}
	if err := s.service.SetBudget(ctx, budget); err != nil {
		return nil, rpcError(err)
	}
	return &pb.Budget{Category: budget.Category, Limit: budget.Limit}, nil
}

func (s *Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*pb.ListBudgetsResponse, error) {
	budgets, err := s.service.ListBudgets(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	result := make([]*pb.Budget, len(budgets))
	for i, budget := range budgets {
		result[i] = &pb.Budget{Category: budget.Category, Limit: budget.Limit}
	}
	return &pb.ListBudgetsResponse{Budgets: result}, nil
}

func (s *Server) GetReportSummary(ctx context.Context, req *pb.ReportSummaryRequest) (*pb.ReportSummaryResponse, error) {
	from, fromErr := time.Parse(time.DateOnly, req.GetFrom())
	to, toErr := time.Parse(time.DateOnly, req.GetTo())
	if fromErr != nil || toErr != nil {
		return nil, status.Error(codes.InvalidArgument, "from and to must be dates in YYYY-MM-DD format")
	}
	if from.After(to) {
		return nil, status.Error(codes.InvalidArgument, "from must not be after to")
	}
	totals, err := s.service.GetReportSummary(ctx, from, to)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.ReportSummaryResponse{Totals: totals}, nil
}

func rpcError(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	case errors.Is(err, ledger.ErrNegativeAmount):
		return status.Error(codes.InvalidArgument, "invalid amount")
	case errors.Is(err, ledger.ErrNegativeLimit):
		return status.Error(codes.InvalidArgument, "invalid limit")
	case errors.Is(err, ledger.ErrNullCategory):
		return status.Error(codes.InvalidArgument, "invalid category")
	case errors.Is(err, ledger.ErrInvalidDate):
		return status.Error(codes.InvalidArgument, "invalid date")
	case errors.Is(err, ledger.ErrBudget):
		return status.Error(codes.FailedPrecondition, "budget exceeded")
	default:
		log.Printf("Ledger: ошибка сервиса: %v", err)
		return status.Error(codes.Internal, "internal server error")
	}
}
