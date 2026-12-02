package rpc

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Glide28/go_hw_10/ledger"
	ledgerv1 "github.com/Glide28/go_hw_10/ledger/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type fakeService struct{}

func (fakeService) SetBudget(_ context.Context, value ledger.Budget) (ledger.Budget, error) {
	return value, nil
}

func (fakeService) ListBudgets(context.Context) ([]ledger.Budget, error) { return nil, nil }

func (fakeService) AddTransaction(_ context.Context, value ledger.Transaction) (ledger.Transaction, error) {
	if value.Date.IsZero() {
		return ledger.Transaction{}, ledger.ErrInvalidArgument
	}
	switch value.Category {
	case "over-budget":
		return ledger.Transaction{}, ledger.ErrBudgetExceeded
	case "database-failure":
		return ledger.Transaction{}, errors.New("database detail")
	}
	value.ID = 7
	return value, nil
}

func (fakeService) BulkImport(_ context.Context, items []ledger.Transaction, _ int) (ledger.ImportSummary, error) {
	return ledger.ImportSummary{Accepted: len(items)}, nil
}

func (fakeService) ListTransactions(context.Context) ([]ledger.Transaction, error) { return nil, nil }
func (fakeService) GetReportSummary(context.Context, time.Time, time.Time) ([]ledger.ReportItem, error) {
	return []ledger.ReportItem{{Category: "food", Total: 50}}, nil
}

func TestGeneratedLedgerRPC(t *testing.T) {
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	Register(server, fakeService{})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///ledger",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := ledgerv1.NewLedgerServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	tx, err := client.AddTransaction(ctx, &ledgerv1.CreateTransactionRequest{Date: "2026-11-30", Amount: 50, Category: "food"})
	if err != nil || tx.GetId() != 7 || tx.GetDate() != "2026-11-30" {
		t.Fatalf("AddTransaction = %v, %v", tx, err)
	}
	report, err := client.GetReportSummary(ctx, &ledgerv1.ReportSummaryRequest{From: "2026-11-01", To: "2026-11-30"})
	if err != nil || report.GetTotals()["food"] != 50 {
		t.Fatalf("GetReportSummary = %v, %v", report, err)
	}

	for _, test := range []struct {
		category string
		date     string
		want     codes.Code
	}{
		{"food", "bad-date", codes.InvalidArgument},
		{"over-budget", "2026-11-30", codes.FailedPrecondition},
		{"database-failure", "2026-11-30", codes.Internal},
	} {
		_, err := client.AddTransaction(ctx, &ledgerv1.CreateTransactionRequest{Category: test.category, Date: test.date})
		if status.Code(err) != test.want {
			t.Errorf("AddTransaction(%q, %q) = %v, want %v", test.category, test.date, err, test.want)
		}
		if test.want == codes.Internal && status.Convert(err).Message() != "internal server error" {
			t.Errorf("internal message = %v", err)
		}
	}
}
