package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
	"github.com/eventflow/eventflow/services/payment/internal/port"
)

func okCallback(mod func(*port.CallbackResult)) *scriptGW {
	return &scriptGW{provider: domain.ProviderSandbox, verify: func(map[string]string) (port.CallbackResult, error) {
		cb := port.CallbackResult{Valid: true, ProviderTxnID: "txn-1", OrderID: "ord-1", AmountCents: 1000, Status: domain.StatusSucceeded}
		if mod != nil {
			mod(&cb)
		}
		return cb, nil
	}}
}

func webhookIn() app.ProcessWebhookInput {
	return app.ProcessWebhookInput{Provider: domain.ProviderSandbox, Params: map[string]string{}, TraceID: "tr-1"}
}

func TestWebhook_GatewayLookupError_Propagated(t *testing.T) {
	uc := app.NewProcessWebhookUseCase(&scriptRepo{}, scriptReg{err: domain.ErrProviderDisabled}, nil, discardLog())
	_, err := uc.Execute(context.Background(), webhookIn())
	if !errors.Is(err, domain.ErrProviderDisabled) {
		t.Fatalf("want ErrProviderDisabled, got %v", err)
	}
}

func TestWebhook_VerifyCallbackError_IsGatewayCommunication(t *testing.T) {
	gw := &scriptGW{verify: func(map[string]string) (port.CallbackResult, error) { return port.CallbackResult{}, errInfra }}
	uc := app.NewProcessWebhookUseCase(&scriptRepo{}, scriptReg{gw: gw}, nil, discardLog())
	_, err := uc.Execute(context.Background(), webhookIn())
	if !errors.Is(err, domain.ErrGatewayCommunication) {
		t.Fatalf("want ErrGatewayCommunication, got %v", err)
	}
}

// AC-3: custom replay window and skew are honoured (default 5 min would accept a 30s old webhook).
func TestWebhook_WithReplayWindow_RejectsOldAndFuture(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for name, ts := range map[string]time.Time{
		"older than custom window":  now.Add(-30 * time.Second),
		"future beyond custom skew": now.Add(10 * time.Second),
	} {
		t.Run(name, func(t *testing.T) {
			gw := okCallback(func(cb *port.CallbackResult) { cb.Timestamp = ts })
			uc := app.NewProcessWebhookUseCase(&scriptRepo{}, scriptReg{gw: gw}, fixedClock{currentTime: now}, discardLog()).
				WithReplayWindow(10*time.Second, 2*time.Second)
			res, err := uc.Execute(context.Background(), webhookIn())
			if !errors.Is(err, domain.ErrReplayDetected) || res.Success {
				t.Fatalf("want ErrReplayDetected and no success, got res=%+v err=%v", res, err)
			}
		})
	}
}

func TestWebhook_NilClock_UsesSystemClock_AcceptsFreshTimestamp(t *testing.T) {
	var got domain.ProcessWebhookParams
	repo := &scriptRepo{success: func(p domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
		got = p
		return domain.WebhookProcessResult{Success: true, OrderID: p.OrderID}, nil
	}}
	gw := okCallback(func(cb *port.CallbackResult) { cb.Timestamp = time.Now() })
	uc := app.NewProcessWebhookUseCase(repo, scriptReg{gw: gw}, nil, discardLog())
	res, err := uc.Execute(context.Background(), webhookIn())
	if err != nil || !res.Success || got.OrderID != "ord-1" || got.Currency != "VND" {
		t.Fatalf("res=%+v err=%v params=%+v", res, err, got)
	}
}

// The order id is resolved from payment -> order_id -> orderId -> vnp_OrderInfo, in that order.
func TestWebhook_OrderIDResolution(t *testing.T) {
	tests := []struct {
		name   string
		cb     func(*port.CallbackResult)
		params map[string]string
		repoGP func(string) (domain.Payment, error)
		want   string
	}{
		{"from payment record", func(cb *port.CallbackResult) { cb.OrderID = ""; cb.PaymentID = "pay-9" },
			nil, func(string) (domain.Payment, error) { return domain.Payment{OrderID: "ord-from-pay"}, nil }, "ord-from-pay"},
		{"payment lookup fails falls back to order_id param", func(cb *port.CallbackResult) { cb.OrderID = ""; cb.PaymentID = "pay-9" },
			map[string]string{"order_id": "ord-param"}, func(string) (domain.Payment, error) { return domain.Payment{}, errInfra }, "ord-param"},
		{"orderId param", func(cb *port.CallbackResult) { cb.OrderID = "" },
			map[string]string{"orderId": "ord-camel"}, nil, "ord-camel"},
		{"vnp_OrderInfo param", func(cb *port.CallbackResult) { cb.OrderID = "" },
			map[string]string{"vnp_OrderInfo": "ord-vnp"}, nil, "ord-vnp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got domain.ProcessWebhookParams
			repo := &scriptRepo{getPayment: tt.repoGP, success: func(p domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
				got = p
				return domain.WebhookProcessResult{Success: true}, nil
			}}
			uc := app.NewProcessWebhookUseCase(repo, scriptReg{gw: okCallback(tt.cb)}, nil, discardLog())
			in := webhookIn()
			in.Params = tt.params
			if _, err := uc.Execute(context.Background(), in); err != nil {
				t.Fatal(err)
			}
			if got.OrderID != tt.want {
				t.Fatalf("order id = %q, want %q", got.OrderID, tt.want)
			}
		})
	}
}

func TestWebhook_Success_InboxSaveFails_ReturnsError(t *testing.T) {
	repo := &scriptRepo{
		success: func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
			return domain.WebhookProcessResult{}, domain.ErrOrderNotFound
		},
		saveInbox: func(domain.PaymentInboxItem) (int64, error) { return 0, errInfra },
	}
	uc := app.NewProcessWebhookUseCase(repo, scriptReg{gw: okCallback(nil)}, nil, discardLog())
	res, err := uc.Execute(context.Background(), webhookIn())
	if !errors.Is(err, errInfra) || res.StoredInInbox {
		t.Fatalf("webhook must not be acked when inbox save fails: res=%+v err=%v", res, err)
	}
}

func TestWebhook_Success_AmountMismatch_NotAcked(t *testing.T) {
	repo := &scriptRepo{success: func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
		return domain.WebhookProcessResult{}, domain.ErrAmountMismatch
	}}
	uc := app.NewProcessWebhookUseCase(repo, scriptReg{gw: okCallback(nil)}, nil, discardLog())
	res, err := uc.Execute(context.Background(), webhookIn())
	if !errors.Is(err, domain.ErrAmountMismatch) || res.Success {
		t.Fatalf("want ErrAmountMismatch without success, got res=%+v err=%v", res, err)
	}
}

func TestWebhook_Success_GenericTxError_Propagated(t *testing.T) {
	repo := &scriptRepo{success: func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
		return domain.WebhookProcessResult{}, errInfra
	}}
	uc := app.NewProcessWebhookUseCase(repo, scriptReg{gw: okCallback(nil)}, nil, discardLog())
	if _, err := uc.Execute(context.Background(), webhookIn()); !errors.Is(err, errInfra) {
		t.Fatalf("want errInfra, got %v", err)
	}
}

func TestWebhook_Success_AlreadyDone_ReturnsNoOp(t *testing.T) {
	repo := &scriptRepo{success: func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
		return domain.WebhookProcessResult{Success: true, AlreadyDone: true}, nil
	}}
	uc := app.NewProcessWebhookUseCase(repo, scriptReg{gw: okCallback(nil)}, nil, discardLog())
	res, err := uc.Execute(context.Background(), webhookIn())
	if err != nil || !res.AlreadyDone {
		t.Fatalf("duplicate webhook must be a no-op success: res=%+v err=%v", res, err)
	}
}

func failedCB(cb *port.CallbackResult) { cb.Status = domain.StatusFailed }

func TestWebhook_Failed_OrderNotFound_InboxSaveFails(t *testing.T) {
	repo := &scriptRepo{
		failed: func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
			return domain.WebhookProcessResult{}, domain.ErrOrderNotFound
		},
		saveInbox: func(domain.PaymentInboxItem) (int64, error) { return 0, errInfra },
	}
	uc := app.NewProcessWebhookUseCase(repo, scriptReg{gw: okCallback(failedCB)}, nil, discardLog())
	if _, err := uc.Execute(context.Background(), webhookIn()); !errors.Is(err, errInfra) {
		t.Fatalf("want errInfra, got %v", err)
	}
}

func TestWebhook_Failed_OrderNotFound_StoredInInbox(t *testing.T) {
	var saved domain.PaymentInboxItem
	repo := &scriptRepo{
		failed: func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
			return domain.WebhookProcessResult{}, domain.ErrOrderNotFound
		},
		saveInbox: func(i domain.PaymentInboxItem) (int64, error) {
			saved = i
			return 7, nil
		},
	}
	uc := app.NewProcessWebhookUseCase(repo, scriptReg{gw: okCallback(failedCB)}, nil, discardLog())
	res, err := uc.Execute(context.Background(), webhookIn())
	if err != nil || !res.StoredInInbox || res.Status != domain.StatusPending {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if saved.Payload["order_id"] != "ord-1" || saved.Payload["status"] != string(domain.StatusFailed) || saved.ProviderTxnID != "txn-1" {
		t.Fatalf("inbox payload wrong: %+v", saved)
	}
}

func TestWebhook_Failed_GenericTxError_Propagated(t *testing.T) {
	repo := &scriptRepo{failed: func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
		return domain.WebhookProcessResult{}, errInfra
	}}
	uc := app.NewProcessWebhookUseCase(repo, scriptReg{gw: okCallback(failedCB)}, nil, discardLog())
	if _, err := uc.Execute(context.Background(), webhookIn()); !errors.Is(err, errInfra) {
		t.Fatalf("want errInfra, got %v", err)
	}
}
