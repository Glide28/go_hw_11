package api

import (
	"context"
	"sort"
	"time"

	ledgerv1 "github.com/Glide28/go_hw_10/gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/protobuf/types/known/emptypb"
)

const dateLayout = "2006-01-02"

type Transaction struct {
	ID          int
	Amount      float64
	Category    string
	Description string
	Date        time.Time
}

type Budget struct {
	Category string
	Limit    float64
}

type ReportItem struct {
	Category string  `json:"category"`
	Total    float64 `json:"total"`
}

type ImportError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type ImportSummary struct {
	Accepted int           `json:"accepted"`
	Rejected int           `json:"rejected"`
	Errors   []ImportError `json:"errors"`
}

type ledgerService interface {
	SetBudget(context.Context, Budget) (Budget, error)
	ListBudgets(context.Context) ([]Budget, error)
	AddTransaction(context.Context, Transaction) (Transaction, error)
	BulkImport(context.Context, []Transaction, int) (ImportSummary, error)
	ListTransactions(context.Context) ([]Transaction, error)
	GetReportSummary(context.Context, time.Time, time.Time) ([]ReportItem, error)
	Ready(context.Context) bool
}

type LedgerClient struct {
	connection *grpc.ClientConn
	rpc        ledgerv1.LedgerServiceClient
	health     healthpb.HealthClient
}

func DialLedger(address string) (*LedgerClient, error) {
	connection, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &LedgerClient{
		connection: connection,
		rpc:        ledgerv1.NewLedgerServiceClient(connection),
		health:     healthpb.NewHealthClient(connection),
	}, nil
}

func (c *LedgerClient) Close() error { return c.connection.Close() }

func (c *LedgerClient) Ready(ctx context.Context) bool {
	value, err := c.health.Check(ctx, &healthpb.HealthCheckRequest{})
	return err == nil && value.GetStatus() == healthpb.HealthCheckResponse_SERVING
}

func (c *LedgerClient) SetBudget(ctx context.Context, budget Budget) (Budget, error) {
	value, err := c.rpc.SetBudget(ctx, &ledgerv1.CreateBudgetRequest{Category: budget.Category, Limit: budget.Limit})
	if err != nil {
		return Budget{}, err
	}
	return Budget{Category: value.GetCategory(), Limit: value.GetLimit()}, nil
}

func (c *LedgerClient) ListBudgets(ctx context.Context) ([]Budget, error) {
	value, err := c.rpc.ListBudgets(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	items := make([]Budget, 0, len(value.GetItems()))
	for _, item := range value.GetItems() {
		items = append(items, Budget{Category: item.GetCategory(), Limit: item.GetLimit()})
	}
	return items, nil
}

func (c *LedgerClient) AddTransaction(ctx context.Context, transaction Transaction) (Transaction, error) {
	value, err := c.rpc.AddTransaction(ctx, toRPCTransaction(transaction))
	if err != nil {
		return Transaction{}, err
	}
	return fromRPCTransaction(value)
}

func (c *LedgerClient) ListTransactions(ctx context.Context) ([]Transaction, error) {
	value, err := c.rpc.ListTransactions(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	items := make([]Transaction, 0, len(value.GetItems()))
	for _, item := range value.GetItems() {
		transaction, err := fromRPCTransaction(item)
		if err != nil {
			return nil, err
		}
		items = append(items, transaction)
	}
	return items, nil
}

func (c *LedgerClient) GetReportSummary(ctx context.Context, from, to time.Time) ([]ReportItem, error) {
	value, err := c.rpc.GetReportSummary(ctx, &ledgerv1.ReportSummaryRequest{
		From: from.Format(dateLayout), To: to.Format(dateLayout),
	})
	if err != nil {
		return nil, err
	}
	items := make([]ReportItem, 0, len(value.GetTotals()))
	for category, total := range value.GetTotals() {
		items = append(items, ReportItem{Category: category, Total: total})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Category < items[j].Category })
	return items, nil
}

func (c *LedgerClient) BulkImport(ctx context.Context, items []Transaction, workers int) (ImportSummary, error) {
	request := &ledgerv1.BulkImportRequest{Workers: int32(workers), Items: make([]*ledgerv1.CreateTransactionRequest, 0, len(items))}
	for _, item := range items {
		request.Items = append(request.Items, toRPCTransaction(item))
	}
	value, err := c.rpc.BulkImport(ctx, request)
	if err != nil {
		return ImportSummary{Errors: []ImportError{}}, err
	}
	summary := ImportSummary{Accepted: int(value.GetAccepted()), Rejected: int(value.GetRejected()),
		Errors: make([]ImportError, 0, len(value.GetErrors()))}
	for _, item := range value.GetErrors() {
		summary.Errors = append(summary.Errors, ImportError{Index: int(item.GetIndex()), Error: item.GetError()})
	}
	return summary, nil
}

func toRPCTransaction(value Transaction) *ledgerv1.CreateTransactionRequest {
	request := &ledgerv1.CreateTransactionRequest{Amount: value.Amount, Category: value.Category, Description: value.Description}
	if !value.Date.IsZero() {
		request.Date = value.Date.Format(dateLayout)
	}
	return request
}

func fromRPCTransaction(value *ledgerv1.Transaction) (Transaction, error) {
	date, err := time.Parse(dateLayout, value.GetDate())
	if err != nil {
		return Transaction{}, err
	}
	return Transaction{ID: int(value.GetId()), Amount: value.GetAmount(), Category: value.GetCategory(),
		Description: value.GetDescription(), Date: date}, nil
}
