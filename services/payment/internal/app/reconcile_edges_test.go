package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

var reconNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func staleOrder(provider domain.Provider) domain.StaleOrderInfo {
	return domain.StaleOrderInfo{OrderID: "ord-1", PaymentID: "pay-1", Provider: provider, ProviderTxnID: "txn-1",
		TotalCents: 5000, Currency: "VND", CreatedAt: reconNow.Add(-time.Hour), UpdatedAt: reconNow.Add(-30 * time.Minute)}
}

func reconRepo(orders ...domain.StaleOrderInfo) *scriptRepo {
	return &scriptRepo{staleOrders: func(time.Duration, int) ([]domain.StaleOrderInfo, error) { return orders, nil }}
}

func reconUC(repo *scriptRepo, reg scriptReg, m *mockMetrics) *app.ReconcileStaleOrdersUseCase {
	if m == nil {
		return app.NewReconcileStaleOrdersUseCase(repo, reg, fixedClock{currentTime: reconNow}, nil, discardLog())
	}
	return app.NewReconcileStaleOrdersUseCase(repo, reg, fixedClock{currentTime: reconNow}, m, discardLog())
}

func TestReconcile_ThresholdAndLimitDefaults(t *testing.T) {
	var gotThreshold time.Duration
	var gotLimit int
	repo := &scriptRepo{staleOrders: func(th time.Duration, l int) ([]domain.StaleOrderInfo, error) {
		gotThreshold, gotLimit = th, l
		return nil, nil
	}}
	uc := app.NewReconcileStaleOrdersUseCase(repo, scriptReg{}, nil, nil, discardLog())
	if _, err := uc.Execute(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	if gotThreshold != 15*time.Minute || gotLimit != 50 {
		t.Fatalf("defaults: threshold=%v limit=%d, want 15m/50", gotThreshold, gotLimit)
	}
	uc.WithStaleThreshold(0).WithStaleThreshold(2 * time.Minute) // non-positive ignored, positive applied
	if _, err := uc.Execute(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if gotThreshold != 2*time.Minute || gotLimit != 7 {
		t.Fatalf("custom: threshold=%v limit=%d, want 2m/7", gotThreshold, gotLimit)
	}
}

func TestReconcile_ListError(t *testing.T) {
	m := newMockMetrics()
	repo := &scriptRepo{staleOrders: func(time.Duration, int) ([]domain.StaleOrderInfo, error) { return nil, errInfra }}
	_, err := reconUC(repo, scriptReg{}, m).Execute(context.Background(), 10)
	if !errors.Is(err, errInfra) || m.getOutcomeCount("error") != 1 {
		t.Fatalf("err=%v errorCount=%d", err, m.getOutcomeCount("error"))
	}
	// nil metrics must not panic
	if _, err := reconUC(repo, scriptReg{}, nil).Execute(context.Background(), 10); !errors.Is(err, errInfra) {
		t.Fatalf("err=%v", err)
	}
}

func TestReconcile_ContextCancelled_StopsBeforeProcessing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	repo := reconRepo(staleOrder(""))
	res, err := reconUC(repo, scriptReg{}, nil).Execute(ctx, 10)
	if !errors.Is(err, context.Canceled) || res.TotalScanned != 1 || res.HealedCancelled != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

// Orders with no provider are cancelled (stock returned) without calling any gateway.
func TestReconcile_NoProvider(t *testing.T) {
	tests := []struct {
		name    string
		cancel  func(domain.CancelOrderParams) (domain.CancelOrderResult, error)
		outcome string
		check   func(domain.ReconciliationResult) bool
	}{
		{"cancelled", func(domain.CancelOrderParams) (domain.CancelOrderResult, error) {
			return domain.CancelOrderResult{}, nil
		},
			"healed_cancelled", func(r domain.ReconciliationResult) bool { return r.HealedCancelled == 1 }},
		{"already done is skipped", func(domain.CancelOrderParams) (domain.CancelOrderResult, error) {
			return domain.CancelOrderResult{AlreadyDone: true}, nil
		}, "skipped", func(r domain.ReconciliationResult) bool { return r.Skipped == 1 && r.HealedCancelled == 0 }},
		{"tx error counted", func(domain.CancelOrderParams) (domain.CancelOrderResult, error) {
			return domain.CancelOrderResult{}, errInfra
		}, "error", func(r domain.ReconciliationResult) bool { return r.Errors == 1 }},
	}
	for _, tt := range tests {
		for _, withMetrics := range []bool{true, false} {
			t.Run(tt.name, func(t *testing.T) {
				repo := reconRepo(staleOrder(""))
				repo.cancelTx = tt.cancel
				var m *mockMetrics
				if withMetrics {
					m = newMockMetrics()
				}
				res, err := reconUC(repo, scriptReg{}, m).Execute(context.Background(), 10)
				if err != nil || !tt.check(res) {
					t.Fatalf("res=%+v err=%v", res, err)
				}
				if m != nil && m.getOutcomeCount(tt.outcome) != 1 {
					t.Fatalf("metric %s = %d, want 1", tt.outcome, m.getOutcomeCount(tt.outcome))
				}
			})
		}
	}
}

func TestReconcile_RegistryError_CountedAsError(t *testing.T) {
	for _, withMetrics := range []bool{true, false} {
		var m *mockMetrics
		if withMetrics {
			m = newMockMetrics()
		}
		res, err := reconUC(reconRepo(staleOrder(domain.ProviderVNPay)), scriptReg{err: domain.ErrUnsupportedProvider}, m).Execute(context.Background(), 10)
		if err != nil || res.Errors != 1 {
			t.Fatalf("res=%+v err=%v", res, err)
		}
		if m != nil && m.getOutcomeCount("error") != 1 {
			t.Fatal("error metric not incremented")
		}
	}
}

func queryGW(r domain.PaymentQueryResult, err error) scriptReg {
	return scriptReg{gw: &scriptGW{query: func(domain.PaymentQueryRequest) (domain.PaymentQueryResult, error) { return r, err }}}
}

func TestReconcile_GatewayQuery_Outcomes(t *testing.T) {
	tests := []struct {
		name    string
		query   domain.PaymentQueryResult
		qErr    error
		success func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error)
		cancel  func(domain.CancelOrderParams) (domain.CancelOrderResult, error)
		outcome string
		want    domain.ReconciliationResult
	}{
		{name: "query error skipped", qErr: errInfra, outcome: "skipped", want: domain.ReconciliationResult{TotalScanned: 1, Skipped: 1}},
		{name: "paid heals using order total and gateway txn id", query: domain.PaymentQueryResult{Status: domain.StatusSucceeded, ProviderTxnID: "gw-txn"},
			success: func(p domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
				if p.ProviderTxnID != "gw-txn" || p.AmountCents != 5000 || p.Status != domain.StatusSucceeded || p.OrderID != "ord-1" {
					return domain.WebhookProcessResult{}, errors.New("unexpected params")
				}
				return domain.WebhookProcessResult{}, nil
			}, outcome: "healed_paid", want: domain.ReconciliationResult{TotalScanned: 1, HealedPaid: 1}},
		{name: "paid falls back to stored txn id", query: domain.PaymentQueryResult{Status: domain.StatusSucceeded},
			success: func(p domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
				if p.ProviderTxnID != "txn-1" {
					return domain.WebhookProcessResult{}, errors.New("txn id not defaulted")
				}
				return domain.WebhookProcessResult{}, nil
			}, outcome: "healed_paid", want: domain.ReconciliationResult{TotalScanned: 1, HealedPaid: 1}},
		{name: "paid tx error", query: domain.PaymentQueryResult{Status: domain.StatusSucceeded},
			success: func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
				return domain.WebhookProcessResult{}, errInfra
			},
			outcome: "error", want: domain.ReconciliationResult{TotalScanned: 1, Errors: 1}},
		{name: "paid already done skipped", query: domain.PaymentQueryResult{Status: domain.StatusSucceeded},
			success: func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
				return domain.WebhookProcessResult{AlreadyDone: true}, nil
			}, outcome: "skipped", want: domain.ReconciliationResult{TotalScanned: 1, Skipped: 1}},
		{name: "failed heals cancelled", query: domain.PaymentQueryResult{Status: domain.StatusFailed, Message: "expired"},
			cancel: func(p domain.CancelOrderParams) (domain.CancelOrderResult, error) {
				if p.PaymentID != "pay-1" {
					return domain.CancelOrderResult{}, errors.New("payment id missing")
				}
				return domain.CancelOrderResult{}, nil
			}, outcome: "healed_cancelled", want: domain.ReconciliationResult{TotalScanned: 1, HealedCancelled: 1}},
		{name: "failed cancel error", query: domain.PaymentQueryResult{Status: domain.StatusFailed},
			cancel: func(domain.CancelOrderParams) (domain.CancelOrderResult, error) {
				return domain.CancelOrderResult{}, errInfra
			},
			outcome: "error", want: domain.ReconciliationResult{TotalScanned: 1, Errors: 1}},
		{name: "failed already cancelled skipped", query: domain.PaymentQueryResult{Status: domain.StatusFailed},
			cancel: func(domain.CancelOrderParams) (domain.CancelOrderResult, error) {
				return domain.CancelOrderResult{AlreadyDone: true}, nil
			}, outcome: "skipped", want: domain.ReconciliationResult{TotalScanned: 1, Skipped: 1}},
		{name: "unknown status skipped", query: domain.PaymentQueryResult{Status: "WEIRD"}, outcome: "skipped",
			want: domain.ReconciliationResult{TotalScanned: 1, Skipped: 1}},
	}
	for _, tt := range tests {
		for _, withMetrics := range []bool{true, false} {
			t.Run(tt.name, func(t *testing.T) {
				repo := reconRepo(staleOrder(domain.ProviderVNPay))
				repo.success, repo.cancelTx = tt.success, tt.cancel
				var m *mockMetrics
				if withMetrics {
					m = newMockMetrics()
				}
				res, err := reconUC(repo, queryGW(tt.query, tt.qErr), m).Execute(context.Background(), 10)
				if err != nil {
					t.Fatal(err)
				}
				res.Duration = 0
				if res != tt.want {
					t.Fatalf("result = %+v, want %+v", res, tt.want)
				}
				if m != nil {
					if m.getOutcomeCount(tt.outcome) != 1 {
						t.Fatalf("metric %s = %d, want 1", tt.outcome, m.getOutcomeCount(tt.outcome))
					}
					if tt.outcome == "healed_paid" && len(m.lagRecords) != 1 {
						t.Fatalf("webhook lag must be observed once for healed paid, got %d", len(m.lagRecords))
					}
				}
			})
		}
	}
}
