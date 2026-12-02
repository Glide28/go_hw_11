package rpc

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/Glide28/go_hw_10/ledger"
	ledgerv1 "github.com/Glide28/go_hw_10/ledger/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

const dateLayout = "2006-01-02"

type Server struct {
	ledgerv1.UnimplementedLedgerServiceServer
	service ledger.Service
}

func Register(server grpc.ServiceRegistrar, service ledger.Service) {
	ledgerv1.RegisterLedgerServiceServer(server, &Server{service: service})
}

func (s *Server) AddTransaction(ctx context.Context, request *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	value, err := s.service.AddTransaction(ctx, transactionRequest(request))
	if err != nil {
		return nil, mapServerError(err)
	}
	return transactionResponse(value), nil
}

func (s *Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListTransactionsResponse, error) {
	items, err := s.service.ListTransactions(ctx)
	if err != nil {
		return nil, mapServerError(err)
	}
	response := &ledgerv1.ListTransactionsResponse{Items: make([]*ledgerv1.Transaction, 0, len(items))}
	for _, item := range items {
		response.Items = append(response.Items, transactionResponse(item))
	}
	return response, nil
}

func (s *Server) SetBudget(ctx context.Context, request *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	value, err := s.service.SetBudget(ctx, ledger.Budget{Category: request.GetCategory(), Limit: request.GetLimit()})
	if err != nil {
		return nil, mapServerError(err)
	}
	return budgetResponse(value), nil
}

func (s *Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListBudgetsResponse, error) {
	items, err := s.service.ListBudgets(ctx)
	if err != nil {
		return nil, mapServerError(err)
	}
	response := &ledgerv1.ListBudgetsResponse{Items: make([]*ledgerv1.Budget, 0, len(items))}
	for _, item := range items {
		response.Items = append(response.Items, budgetResponse(item))
	}
	return response, nil
}

func (s *Server) GetReportSummary(ctx context.Context, request *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
	from, fromErr := time.Parse(dateLayout, request.GetFrom())
	to, toErr := time.Parse(dateLayout, request.GetTo())
	if fromErr != nil || toErr != nil || to.Before(from) {
		return nil, status.Error(codes.InvalidArgument, "use YYYY-MM-DD dates with from <= to")
	}
	items, err := s.service.GetReportSummary(ctx, from, to)
	if err != nil {
		return nil, mapServerError(err)
	}
	response := &ledgerv1.ReportSummaryResponse{Totals: make(map[string]float64, len(items))}
	for _, item := range items {
		response.Totals[item.Category] = item.Total
	}
	return response, nil
}

func (s *Server) BulkImport(ctx context.Context, request *ledgerv1.BulkImportRequest) (*ledgerv1.BulkImportResponse, error) {
	if request.GetWorkers() < 0 || request.GetWorkers() > 64 {
		return nil, status.Error(codes.InvalidArgument, "workers must be between 0 and 64")
	}
	items := make([]ledger.Transaction, 0, len(request.GetItems()))
	for _, item := range request.GetItems() {
		items = append(items, transactionRequest(item))
	}
	summary, err := s.service.BulkImport(ctx, items, int(request.GetWorkers()))
	if err != nil {
		return nil, mapServerError(err)
	}
	response := &ledgerv1.BulkImportResponse{Accepted: int32(summary.Accepted), Rejected: int32(summary.Rejected)}
	for _, item := range summary.Errors {
		response.Errors = append(response.Errors, &ledgerv1.ImportError{Index: int32(item.Index), Error: item.Error})
	}
	return response, nil
}

func transactionRequest(request *ledgerv1.CreateTransactionRequest) ledger.Transaction {
	// Invalid dates become zero and are rejected by the domain, including per bulk row.
	date, _ := time.Parse(dateLayout, request.GetDate())
	return ledger.Transaction{Amount: request.GetAmount(), Category: request.GetCategory(), Description: request.GetDescription(), Date: date}
}

func transactionResponse(value ledger.Transaction) *ledgerv1.Transaction {
	return &ledgerv1.Transaction{Id: int64(value.ID), Amount: value.Amount, Category: value.Category,
		Description: value.Description, Date: value.Date.Format(dateLayout)}
}

func budgetResponse(value ledger.Budget) *ledgerv1.Budget {
	return &ledgerv1.Budget{Category: value.Category, Limit: value.Limit}
}

func mapServerError(err error) error {
	switch {
	case errors.Is(err, ledger.ErrInvalidArgument):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ledger.ErrBudgetExceeded):
		return status.Error(codes.FailedPrecondition, "budget exceeded")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		log.Printf("Ledger request failed: %v", err)
		return status.Error(codes.Internal, "internal server error")
	}
}
