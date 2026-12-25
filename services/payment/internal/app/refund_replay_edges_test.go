package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

func refundOrder(status string) domain.RefundOrderInfo {
	return domain.RefundOrderInfo{OrderID: "ord-1", PaymentID: "pay-1", Status: status, TotalCents: 7000, Currency: "VND", Provider: domain.ProviderVNPay, ProviderTxnID: "txn-1"}
}

func refundRepo(orders ...domain.RefundOrderInfo) *scriptRepo {
	return &scriptRepo{
		paidByEvent:   func(string, int) ([]domain.RefundOrderInfo, error) { return orders, nil },
		markRefunding: func(string) error { return nil },
		refundOK: func(p domain.ProcessRefundParams) (domain.ProcessRefundResult, error) {
			return domain.ProcessRefundResult{OrderID: p.OrderID, Status: "REFUNDED"}, nil
		},
		refundFailed: func(string, string, string) error { return nil },
	}
}

func refundGW(res domain.PaymentRefundResult, err error) scriptReg {
	return scriptReg{def: domain.ProviderSandbox, gw: &scriptGW{refund: func(domain.PaymentRefundRequest) (domain.PaymentRefundResult, error) { return res, err }}}
}

func refundUC(repo *scriptRepo, reg scriptReg) *app.RefundCancelledEventUseCase {
	return app.NewRefundCancelledEventUseCase(repo, reg, fixedClock{currentTime: reconNow}, discardLog())
}

func TestRefund_InputValidationAndListError(t *testing.T) {
	uc := refundUC(refundRepo(), refundGW(domain.PaymentRefundResult{}, nil))
	if _, err := uc.Execute(context.Background(), app.RefundCancelledEventInput{}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty event id: want ErrInvalidInput, got %v", err)
	}
	repo := &scriptRepo{paidByEvent: func(string, int) ([]domain.RefundOrderInfo, error) { return nil, errInfra }}
	if _, err := refundUC(repo, scriptReg{}).Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"}); !errors.Is(err, errInfra) {
		t.Fatalf("list error: want errInfra, got %v", err)
	}
}

func TestRefund_NilClockAndDefaults(t *testing.T) {
	var gotLimit int
	repo := refundRepo()
	repo.paidByEvent = func(_ string, l int) ([]domain.RefundOrderInfo, error) { gotLimit = l; return nil, nil }
	uc := app.NewRefundCancelledEventUseCase(repo, scriptReg{}, nil, discardLog())
	out, err := uc.Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"})
	if err != nil || gotLimit != 50 || out.TotalOrders != 0 || out.Duration < 0 {
		t.Fatalf("out=%+v err=%v limit=%d", out, err, gotLimit)
	}
}

func TestRefund_AlreadyRefundedOrder_SkippedWithoutGatewayCall(t *testing.T) {
	// A nil gateway func would panic if the gateway were called.
	uc := refundUC(refundRepo(refundOrder("REFUNDED")), scriptReg{gw: &scriptGW{}})
	out, err := uc.Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"})
	if err != nil || out.SkippedCount != 1 || out.RefundedCount != 0 || len(out.OrderResults) != 1 || !out.OrderResults[0].AlreadyDone {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestRefund_MarkRefundingFails_CountedFailedNoGatewayCall(t *testing.T) {
	repo := refundRepo(refundOrder("PAID"))
	repo.markRefunding = func(string) error { return errInfra }
	out, err := refundUC(repo, scriptReg{gw: &scriptGW{}}).Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"})
	if err != nil || out.FailedCount != 1 || out.RefundedCount != 0 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

// EV-154: tien trinh khac dang giu lease -> khong goi cong, khong tinh la loi, dem InProgressCount.
func TestRefund_ClaimHeldElsewhere_NoGatewayCall(t *testing.T) {
	for _, st := range []string{"PAID", "REFUNDING"} {
		repo := refundRepo(refundOrder(st))
		repo.markRefunding = func(string) error { return domain.ErrRefundInProgress }
		repo.refundFailed = func(_, _, _ string) error {
			t.Fatal("khong duoc ghi loi hoan tien cho don dang do ben khac giu")
			return nil
		}
		gw := &scriptGW{refund: func(domain.PaymentRefundRequest) (domain.PaymentRefundResult, error) {
			t.Fatal("khong duoc goi cong khi ben khac dang giu lease")
			return domain.PaymentRefundResult{}, nil
		}}
		out, err := refundUC(repo, scriptReg{gw: gw}).Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"})
		if err != nil || out.InProgressCount != 1 || out.FailedCount != 0 || out.RefundedCount != 0 {
			t.Fatalf("%s: out=%+v err=%v", st, out, err)
		}
	}
}

// EV-154: ben khac vua hoan xong sau khi doc danh sach -> bo qua, KHONG goi cong lan hai.
func TestRefund_AlreadyRefundedAtClaim_SkippedNoGatewayCall(t *testing.T) {
	repo := refundRepo(refundOrder("ISSUED"))
	repo.markRefunding = func(string) error { return domain.ErrAlreadyRefunded }
	gw := &scriptGW{refund: func(domain.PaymentRefundRequest) (domain.PaymentRefundResult, error) {
		t.Fatal("khong duoc goi cong cho don da REFUNDED")
		return domain.PaymentRefundResult{}, nil
	}}
	out, err := refundUC(repo, scriptReg{gw: gw}).Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"})
	if err != nil || out.SkippedCount != 1 || out.FailedCount != 0 || len(out.OrderResults) != 1 || !out.OrderResults[0].AlreadyDone {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestRefund_RegistryError_RecordsRefundFailure(t *testing.T) {
	order := refundOrder("PAID")
	order.Provider = "" // falls back to default provider
	repo := refundRepo(order)
	var gotReason, gotPay string
	repo.refundFailed = func(_, p, r string) error { gotPay, gotReason = p, r; return nil }
	out, err := refundUC(repo, scriptReg{err: domain.ErrUnsupportedProvider, def: domain.ProviderSandbox}).Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"})
	if err != nil || out.FailedCount != 1 || gotPay != "pay-1" || gotReason != domain.ErrUnsupportedProvider.Error() {
		t.Fatalf("out=%+v err=%v pay=%q reason=%q", out, err, gotPay, gotReason)
	}
}

func TestRefund_GatewayRejection_ReasonRecorded(t *testing.T) {
	tests := []struct {
		name       string
		res        domain.PaymentRefundResult
		err        error
		wantReason string
	}{
		{"transport error", domain.PaymentRefundResult{}, errInfra, errInfra.Error()},
		{"declined with message", domain.PaymentRefundResult{Status: domain.StatusFailed, Message: "insufficient merchant balance"}, nil, "insufficient merchant balance"},
		{"declined without message", domain.PaymentRefundResult{Status: domain.StatusFailed}, nil, "cong thanh toan tu choi hoan tien"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := refundRepo(refundOrder("REFUNDING"))
			var gotReason string
			repo.refundFailed = func(_, _, r string) error { gotReason = r; return nil }
			// EV-154: don REFUNDING cung phai gianh lease truoc khi goi cong (chong hoan trung giua
			// consumer, sweeper va endpoint Ops), dung mot lan.
			claims := 0
			repo.markRefunding = func(string) error { claims++; return nil }
			out, err := refundUC(repo, refundGW(tt.res, tt.err)).Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"})
			if err != nil || out.FailedCount != 1 || out.RefundedCount != 0 || gotReason != tt.wantReason {
				t.Fatalf("out=%+v err=%v reason=%q", out, err, gotReason)
			}
			if claims != 1 {
				t.Fatalf("so lan gianh lease = %d, muon 1", claims)
			}
		})
	}
}

func TestRefund_DBFailureAfterGatewayRefund_CountedFailed(t *testing.T) {
	repo := refundRepo(refundOrder("PAID"))
	repo.refundOK = func(domain.ProcessRefundParams) (domain.ProcessRefundResult, error) {
		return domain.ProcessRefundResult{}, errInfra
	}
	out, err := refundUC(repo, refundGW(domain.PaymentRefundResult{Status: domain.StatusRefunded, RefundTxnID: "r1"}, nil)).Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"})
	if err != nil || out.FailedCount != 1 || out.TotalAmount != 0 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestRefund_AlreadyDoneInTx_SkippedAmountNotCounted(t *testing.T) {
	repo := refundRepo(refundOrder("PAID"))
	repo.refundOK = func(p domain.ProcessRefundParams) (domain.ProcessRefundResult, error) {
		return domain.ProcessRefundResult{OrderID: p.OrderID, AlreadyDone: true}, nil
	}
	out, err := refundUC(repo, refundGW(domain.PaymentRefundResult{Status: domain.StatusRefunded}, nil)).Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1"})
	if err != nil || out.SkippedCount != 1 || out.RefundedCount != 0 || out.TotalAmount != 0 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestRefund_SuccessCarriesTraceAndAmount(t *testing.T) {
	repo := refundRepo(refundOrder("PAID"))
	var got domain.ProcessRefundParams
	repo.refundOK = func(p domain.ProcessRefundParams) (domain.ProcessRefundResult, error) {
		got = p
		return domain.ProcessRefundResult{OrderID: p.OrderID}, nil
	}
	out, err := refundUC(repo, refundGW(domain.PaymentRefundResult{Status: domain.StatusRefunded, RefundTxnID: "r1"}, nil)).
		Execute(context.Background(), app.RefundCancelledEventInput{EventID: "e1", TraceID: "T", BatchSize: 5})
	if err != nil || out.RefundedCount != 1 || out.TotalAmount != 7000 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if got.TraceID != "T-ord-1" || got.RefundTxnID != "r1" || got.AmountCents != 7000 || got.Reason == "" {
		t.Fatalf("params = %+v", got)
	}
}

// ---- replay inbox ----

func inboxItem(payload map[string]any) domain.PaymentInboxItem {
	return domain.PaymentInboxItem{ID: 11, Provider: domain.ProviderVNPay, ProviderTxnID: "txn-1", Payload: payload, ReceivedAt: reconNow}
}

func replayRepo(items ...domain.PaymentInboxItem) *scriptRepo {
	return &scriptRepo{
		pendingInbox:  func(int, int) ([]domain.PaymentInboxItem, error) { return items, nil },
		staleInbox:    func(time.Duration, int) ([]domain.StaleInboxRecord, error) { return nil, nil },
		markProcessed: func(int64) error { return nil },
		incAttempts:   func(int64) error { return nil },
	}
}

func TestReplay_NilClock_ListError(t *testing.T) {
	repo := &scriptRepo{pendingInbox: func(int, int) ([]domain.PaymentInboxItem, error) { return nil, errInfra }}
	if _, err := app.NewReplayPaymentInboxUseCase(repo, nil, discardLog()).Execute(context.Background(), 0); !errors.Is(err, errInfra) {
		t.Fatalf("want errInfra, got %v", err)
	}
}

func TestReplay_PayloadParsing(t *testing.T) {
	tests := []struct {
		name       string
		payload    map[string]any
		wantOrder  string
		wantAmount int64
		wantStatus domain.PaymentStatus
	}{
		{"order_id float amount", map[string]any{"order_id": "o1", "amount_cents": float64(100)}, "o1", 100, domain.StatusSucceeded},
		{"orderId int amount", map[string]any{"orderId": "o2", "amount_cents": 200}, "o2", 200, domain.StatusSucceeded},
		{"vnp_OrderInfo int64 amount", map[string]any{"vnp_OrderInfo": "o3", "amount_cents": int64(300)}, "o3", 300, domain.StatusSucceeded},
		{"string amount", map[string]any{"order_id": "o4", "amount_cents": "400"}, "o4", 400, domain.StatusSucceeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := replayRepo(inboxItem(tt.payload))
			var got domain.ProcessWebhookParams
			repo.success = func(p domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
				got = p
				return domain.WebhookProcessResult{}, nil
			}
			res, err := app.NewReplayPaymentInboxUseCase(repo, fixedClock{currentTime: reconNow}, discardLog()).Execute(context.Background(), 10)
			if err != nil || res.Succeeded != 1 {
				t.Fatalf("res=%+v err=%v", res, err)
			}
			if got.OrderID != tt.wantOrder || got.AmountCents != tt.wantAmount || got.Status != tt.wantStatus || got.TraceID != "replay-inbox-11" {
				t.Fatalf("params = %+v", got)
			}
		})
	}
}

func TestReplay_FailedStatus_Paths(t *testing.T) {
	payload := map[string]any{"order_id": "o1", "status": "FAILED"}
	tests := []struct {
		name       string
		failErr    error
		wantRes    domain.ReplayInboxResult
		wantMarked bool
	}{
		{"processed", nil, domain.ReplayInboxResult{TotalScanned: 1, Succeeded: 1}, true},
		{"order still missing", domain.ErrOrderNotFound, domain.ReplayInboxResult{TotalScanned: 1, StillPending: 1}, false},
		{"other error", errInfra, domain.ReplayInboxResult{TotalScanned: 1, Failed: 1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := replayRepo(inboxItem(payload))
			marked, incs := false, 0
			repo.markProcessed = func(int64) error { marked = true; return nil }
			repo.incAttempts = func(int64) error { incs++; return nil }
			repo.failed = func(p domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) {
				if p.Status != domain.StatusFailed {
					t.Errorf("status = %s, want FAILED", p.Status)
				}
				return domain.WebhookProcessResult{}, tt.failErr
			}
			res, err := app.NewReplayPaymentInboxUseCase(repo, nil, discardLog()).Execute(context.Background(), 10)
			if err != nil || res != tt.wantRes || marked != tt.wantMarked {
				t.Fatalf("res=%+v err=%v marked=%v", res, err, marked)
			}
			if tt.wantMarked == (incs != 0) {
				t.Fatalf("attempts incremented %d times, marked=%v (exactly one of the two must happen)", incs, marked)
			}
		})
	}
}

func TestReplay_SuccessPath_ErrorsAndAlreadyDone(t *testing.T) {
	payload := map[string]any{"order_id": "o1", "amount_cents": 1.0}
	tests := []struct {
		name    string
		res     domain.WebhookProcessResult
		err     error
		want    domain.ReplayInboxResult
		wantInc bool
	}{
		{"order missing", domain.WebhookProcessResult{}, domain.ErrOrderNotFound, domain.ReplayInboxResult{TotalScanned: 1, StillPending: 1}, true},
		{"business error", domain.WebhookProcessResult{}, domain.ErrAmountMismatch, domain.ReplayInboxResult{TotalScanned: 1, Failed: 1}, true},
		{"already done", domain.WebhookProcessResult{AlreadyDone: true}, nil, domain.ReplayInboxResult{TotalScanned: 1, AlreadyDone: 1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := replayRepo(inboxItem(payload))
			inc := false
			repo.incAttempts = func(int64) error { inc = true; return nil }
			repo.success = func(domain.ProcessWebhookParams) (domain.WebhookProcessResult, error) { return tt.res, tt.err }
			res, err := app.NewReplayPaymentInboxUseCase(repo, nil, discardLog()).Execute(context.Background(), 10)
			if err != nil || res != tt.want || inc != tt.wantInc {
				t.Fatalf("res=%+v err=%v inc=%v", res, err, inc)
			}
		})
	}
}

func TestReplay_MissingOrderID_CountsFailedAndIncrementsAttempts(t *testing.T) {
	repo := replayRepo(inboxItem(map[string]any{"amount_cents": 1}))
	inc := 0
	repo.incAttempts = func(id int64) error { inc++; return nil }
	res, err := app.NewReplayPaymentInboxUseCase(repo, nil, discardLog()).Execute(context.Background(), 10)
	if err != nil || res.Failed != 1 || inc != 1 {
		t.Fatalf("res=%+v err=%v inc=%d", res, err, inc)
	}
}

func TestReplay_WithMaxAttemptsAndStaleThreshold_PassedToRepo(t *testing.T) {
	repo := replayRepo()
	var gotMax int
	var gotStale time.Duration
	repo.pendingInbox = func(_, m int) ([]domain.PaymentInboxItem, error) { gotMax = m; return nil, nil }
	repo.staleInbox = func(o time.Duration, _ int) ([]domain.StaleInboxRecord, error) {
		gotStale = o
		return []domain.StaleInboxRecord{{ID: 1, Provider: domain.ProviderVNPay, Age: time.Hour}, {ID: 2}}, nil
	}
	uc := app.NewReplayPaymentInboxUseCase(repo, nil, discardLog()).WithMaxAttempts(0).WithMaxAttempts(3).WithStaleThreshold(0).WithStaleThreshold(time.Minute)
	res, err := uc.Execute(context.Background(), 10)
	if err != nil || gotMax != 3 || gotStale != time.Minute || res.StaleDetected != 2 {
		t.Fatalf("res=%+v err=%v max=%d stale=%v", res, err, gotMax, gotStale)
	}
}

func TestReplay_CheckStaleRecords_ErrorAndDefaultLimit(t *testing.T) {
	repo := replayRepo()
	var gotLimit int
	repo.staleInbox = func(_ time.Duration, l int) ([]domain.StaleInboxRecord, error) { gotLimit = l; return nil, errInfra }
	recs, err := app.NewReplayPaymentInboxUseCase(repo, nil, discardLog()).CheckStaleRecords(context.Background(), 0)
	if !errors.Is(err, errInfra) || recs != nil || gotLimit != 50 {
		t.Fatalf("recs=%v err=%v limit=%d", recs, err, gotLimit)
	}
}
