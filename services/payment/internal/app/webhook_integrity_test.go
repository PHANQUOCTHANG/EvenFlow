package app_test

// EV-200 - Toan ven webhook thanh toan (AC-1..AC-5, AC-8) o tang app voi MemoryRepository.
//
// Gia dinh giao dien (implementer phai tuan theo):
//   - Sandbox VerifyCallback doc tham so "amount" (VND, so nguyen) vao CallbackResult.AmountCents.
//   - Thieu "amount" => AmountCents == 0 => repository tu choi bang domain.ErrAmountMismatch
//     (spec AC-3: doi chieu bat buoc, khong ngoai le). Use case tra loi boi errors.Is(err, ErrAmountMismatch).
//   - ProcessPaymentSuccessTx (ca MemoryRepository lan Postgres) so params.AmountCents voi order.TotalCents
//     TRUOC khi doi trang thai, khong ghi outbox, khong doi payment.
//   - ProcessPaymentFailedTx khong ghi de payment SUCCEEDED (hoac don da PAID/ISSUED) va tra
//     WebhookProcessResult{AlreadyDone: true} voi err == nil.
//   - Replay inbox: don co so tien sai khong bi danh PAID; inbox khong bi danh dau processed.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	gatewayadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

const integrityOrderTotal int64 = 50_000_000

var integrityNow = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

func integritySeed(repo *postgres.MemoryRepository, orderID, status string, withPendingPayment bool) {
	repo.SeedOrder(domain.OrderView{
		ID:         orderID,
		EventID:    "evt-integrity",
		IdentityID: "user-integrity",
		Status:     status,
		TotalCents: integrityOrderTotal,
		Currency:   "VND",
		ExpiresAt:  integrityNow.Add(10 * time.Minute),
		CreatedAt:  integrityNow.Add(-2 * time.Minute),
	})
	if withPendingPayment {
		repo.SeedPayment(domain.Payment{
			ID:            "pay-" + orderID,
			OrderID:       orderID,
			Provider:      domain.ProviderSandbox,
			ProviderTxnID: "txn-" + orderID,
			AmountCents:   integrityOrderTotal,
			Currency:      "VND",
			Status:        domain.StatusPending,
			CreatedAt:     integrityNow.Add(-time.Minute),
		})
	}
}

func integrityWebhook(logger *slog.Logger, repo *postgres.MemoryRepository) *app.ProcessWebhookUseCase {
	registry := gatewayadapter.NewRegistry(domain.ProviderSandbox, []string{"sandbox"})
	registry.Register(gatewayadapter.NewSandboxGateway(gatewayadapter.SandboxModeSuccess))
	return app.NewProcessWebhookUseCase(repo, registry, fixedClock{currentTime: integrityNow}, logger)
}

func integrityParams(orderID, status string, amount string) map[string]string {
	p := map[string]string{
		"provider_txn_id": "txn-" + orderID,
		"order_id":        orderID,
		"status":          status,
		"timestamp":       integrityNow.Format(time.RFC3339),
	}
	if amount != "" {
		p["amount"] = amount
	}
	return p
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func assertNoOrderPaid(t *testing.T, repo *postgres.MemoryRepository, orderID string) {
	t.Helper()
	for _, ev := range repo.GetOutboxEvents() {
		if ev["routing_key"] == "order.paid" && ev["aggregate_id"] == orderID {
			t.Fatalf("khong duoc ghi outbox order.paid khi so tien sai/thieu, nhung da co: %v", ev)
		}
	}
}

// AC-1: SUCCESS voi so tien != tong don => ErrAmountMismatch, don giu nguyen, payment khong SUCCEEDED,
// khong outbox order.paid, log WARN.
func TestEV200_AC1_WebhookSuccessWrongAmount_Rejected(t *testing.T) {
	for _, orderStatus := range []string{"HELD", "PAYMENT_PENDING"} {
		orderStatus := orderStatus
		t.Run(orderStatus, func(t *testing.T) {
			repo := postgres.NewMemoryRepository()
			var logBuf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
			orderID := "ord-ac1-" + strings.ToLower(orderStatus)
			integritySeed(repo, orderID, orderStatus, true)

			_, err := integrityWebhook(logger, repo).Execute(context.Background(), app.ProcessWebhookInput{
				Provider: domain.ProviderSandbox,
				Params:   integrityParams(orderID, "SUCCESS", "1"), // DEF-EXP-001: amount=1 cho don 50.000.000
			})
			if !errors.Is(err, domain.ErrAmountMismatch) {
				t.Fatalf("AC-1: mong ErrAmountMismatch, nhan err=%v", err)
			}

			ord, _ := repo.GetOrder(context.Background(), orderID)
			if ord.Status != orderStatus {
				t.Errorf("AC-1: don phai giu nguyen %s, nhan %s", orderStatus, ord.Status)
			}
			pay, perr := repo.GetPayment(context.Background(), "pay-"+orderID)
			if perr != nil {
				t.Fatalf("payment seed mat: %v", perr)
			}
			if pay.Status == domain.StatusSucceeded {
				t.Errorf("AC-1: payment khong duoc thanh SUCCEEDED, nhan %s", pay.Status)
			}
			assertNoOrderPaid(t, repo, orderID)
			if !strings.Contains(logBuf.String(), `"level":"WARN"`) {
				t.Errorf("AC-1: mong log muc WARN khi lech so tien, log=%q", logBuf.String())
			}
		})
	}
}

// AC-2 (regression guard): so tien khop => PAID, payment SUCCEEDED, co outbox order.paid.
func TestEV200_AC2_WebhookSuccessCorrectAmount_Paid(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	orderID := "ord-ac2"
	integritySeed(repo, orderID, "PAYMENT_PENDING", true)

	res, err := integrityWebhook(discardLogger(), repo).Execute(context.Background(), app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox,
		Params:   integrityParams(orderID, "SUCCESS", "50000000"),
	})
	if err != nil {
		t.Fatalf("AC-2: khong mong loi, nhan %v", err)
	}
	if !res.Success || res.AlreadyDone {
		t.Errorf("AC-2: mong Success && !AlreadyDone, nhan %+v", res)
	}
	ord, _ := repo.GetOrder(context.Background(), orderID)
	if ord.Status != "PAID" {
		t.Errorf("AC-2: mong PAID, nhan %s", ord.Status)
	}
	pay, _ := repo.GetPayment(context.Background(), "pay-"+orderID)
	if pay.Status != domain.StatusSucceeded {
		t.Errorf("AC-2: mong payment SUCCEEDED, nhan %s", pay.Status)
	}
	found := false
	for _, ev := range repo.GetOutboxEvents() {
		if ev["routing_key"] == "order.paid" && ev["aggregate_id"] == orderID {
			found = true
		}
	}
	if !found {
		t.Errorf("AC-2: mong outbox order.paid")
	}
}

// AC-3: thieu tham so amount => bi tu choi nhu AC-1 (doi chieu bat buoc).
func TestEV200_AC3_WebhookSuccessMissingAmount_Rejected(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	orderID := "ord-ac3"
	integritySeed(repo, orderID, "PAYMENT_PENDING", true)

	_, err := integrityWebhook(discardLogger(), repo).Execute(context.Background(), app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox,
		Params:   integrityParams(orderID, "SUCCESS", ""), // khong co amount
	})
	if !errors.Is(err, domain.ErrAmountMismatch) {
		t.Fatalf("AC-3: mong ErrAmountMismatch khi thieu amount, nhan err=%v", err)
	}
	ord, _ := repo.GetOrder(context.Background(), orderID)
	if ord.Status != "PAYMENT_PENDING" {
		t.Errorf("AC-3: don phai giu PAYMENT_PENDING, nhan %s", ord.Status)
	}
	assertNoOrderPaid(t, repo, orderID)
}

// AC-4: SUCCEEDED roi moi toi FAILED cung giao dich => 200 already_processed, payment van SUCCEEDED.
// Day la dung thu tu cua loi goc DEF-EXP-002.
func TestEV200_AC4_FailedAfterSucceeded_AlreadyProcessed(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	orderID := "ord-ac4"
	integritySeed(repo, orderID, "PAYMENT_PENDING", true)
	uc := integrityWebhook(discardLogger(), repo)
	ctx := context.Background()

	if _, err := uc.Execute(ctx, app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox, Params: integrityParams(orderID, "SUCCESS", "50000000"),
	}); err != nil {
		t.Fatalf("buoc SUCCESS phai thanh cong: %v", err)
	}

	res, err := uc.Execute(ctx, app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox, Params: integrityParams(orderID, "FAILED", ""),
	})
	if err != nil {
		t.Fatalf("AC-4: FAILED sau SUCCEEDED khong duoc tra loi, nhan %v", err)
	}
	if !res.AlreadyDone {
		t.Errorf("AC-4: mong AlreadyDone=true, nhan %+v", res)
	}
	pay, _ := repo.GetPayment(ctx, "pay-"+orderID)
	if pay.Status != domain.StatusSucceeded {
		t.Errorf("AC-4: payment phai giu SUCCEEDED, nhan %s", pay.Status)
	}
	ord, _ := repo.GetOrder(ctx, orderID)
	if ord.Status != "PAID" {
		t.Errorf("AC-4: don phai giu PAID, nhan %s", ord.Status)
	}
}

// AC-4 (nhanh don da PAID): FAILED voi provider_txn_id khac khi don da PAID => already_processed, khong doi gi.
func TestEV200_AC4_FailedOnAlreadyPaidOrder_AlreadyProcessed(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	orderID := "ord-ac4-paid"
	integritySeed(repo, orderID, "PAID", false)
	repo.SeedPayment(domain.Payment{
		ID: "pay-ac4-paid", OrderID: orderID, Provider: domain.ProviderSandbox,
		ProviderTxnID: "txn-original", AmountCents: integrityOrderTotal, Currency: "VND",
		Status: domain.StatusSucceeded, CreatedAt: integrityNow.Add(-time.Minute),
	})

	params := integrityParams(orderID, "FAILED", "")
	params["provider_txn_id"] = "txn-other-attempt"
	res, err := integrityWebhook(discardLogger(), repo).Execute(context.Background(), app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox, Params: params,
	})
	if err != nil {
		t.Fatalf("AC-4: khong mong loi, nhan %v", err)
	}
	if !res.AlreadyDone {
		t.Errorf("AC-4: mong AlreadyDone=true khi don da PAID, nhan %+v", res)
	}
	pay, _ := repo.GetPayment(context.Background(), "pay-ac4-paid")
	if pay.Status != domain.StatusSucceeded {
		t.Errorf("AC-4: payment SUCCEEDED khong duoc bi ghi de, nhan %s", pay.Status)
	}
	ord, _ := repo.GetOrder(context.Background(), orderID)
	if ord.Status != "PAID" {
		t.Errorf("AC-4: don phai giu PAID, nhan %s", ord.Status)
	}
}

// AC-5 (regression guard): payment PENDING + FAILED => payment FAILED, don chua bi sua.
func TestEV200_AC5_FailedOnPendingPayment_MarksFailed(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	orderID := "ord-ac5"
	integritySeed(repo, orderID, "PAYMENT_PENDING", true)

	res, err := integrityWebhook(discardLogger(), repo).Execute(context.Background(), app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox, Params: integrityParams(orderID, "FAILED", ""),
	})
	if err != nil {
		t.Fatalf("AC-5: khong mong loi, nhan %v", err)
	}
	if res.AlreadyDone {
		t.Errorf("AC-5: AlreadyDone phai false, nhan %+v", res)
	}
	pay, _ := repo.GetPayment(context.Background(), "pay-"+orderID)
	if pay.Status != domain.StatusFailed {
		t.Errorf("AC-5: mong payment FAILED, nhan %s", pay.Status)
	}
	ord, _ := repo.GetOrder(context.Background(), orderID)
	if ord.Status == "PAID" {
		t.Errorf("AC-5: don khong duoc PAID")
	}
}

// AC-8: webhook den truoc don -> luu inbox kem amount; khi don xuat hien voi so tien khop, replay => PAID.
func TestEV200_AC8_ReplayInbox_CorrectAmount_Paid(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	orderID := "ord-ac8-ok"
	uc := integrityWebhook(discardLogger(), repo)
	ctx := context.Background()

	res, err := uc.Execute(ctx, app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox, Params: integrityParams(orderID, "SUCCESS", "50000000"),
	})
	if err != nil || !res.StoredInInbox {
		t.Fatalf("AC-8: webhook den truoc don phai vao inbox, res=%+v err=%v", res, err)
	}

	integritySeed(repo, orderID, "PAYMENT_PENDING", false)
	replayRes, err := app.NewReplayPaymentInboxUseCase(repo, fixedClock{currentTime: integrityNow}, discardLogger()).Execute(ctx, 10)
	if err != nil {
		t.Fatalf("replay loi: %v", err)
	}
	if replayRes.Succeeded != 1 {
		t.Errorf("AC-8: mong replay Succeeded=1 (inbox mang amount_cents=50000000), nhan %+v", replayRes)
	}
	ord, _ := repo.GetOrder(ctx, orderID)
	if ord.Status != "PAID" {
		t.Errorf("AC-8: mong PAID sau replay dung so tien, nhan %s", ord.Status)
	}
}

// AC-8: inbox mang so tien sai => don KHONG PAID, inbox o lai (khong processed).
func TestEV200_AC8_ReplayInbox_WrongAmount_NotPaid(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	orderID := "ord-ac8-bad"
	ctx := context.Background()
	integritySeed(repo, orderID, "PAYMENT_PENDING", false)

	if _, err := repo.SavePaymentInbox(ctx, domain.PaymentInboxItem{
		Provider:      domain.ProviderSandbox,
		ProviderTxnID: "txn-" + orderID,
		Payload:       map[string]any{"order_id": orderID, "amount_cents": int64(1), "status": "SUCCEEDED"},
		ReceivedAt:    integrityNow.Add(-time.Minute),
	}); err != nil {
		t.Fatalf("seed inbox: %v", err)
	}

	replayRes, err := app.NewReplayPaymentInboxUseCase(repo, fixedClock{currentTime: integrityNow}, discardLogger()).Execute(ctx, 10)
	if err != nil {
		t.Fatalf("replay loi: %v", err)
	}
	if replayRes.Succeeded != 0 || replayRes.AlreadyDone != 0 {
		t.Errorf("AC-8: inbox sai tien khong duoc tinh la thanh cong, nhan %+v", replayRes)
	}
	if replayRes.Failed != 1 {
		t.Errorf("AC-8 (plan review 2c): inbox sai tien phai duoc dem Failed=1, nhan %+v", replayRes)
	}
	ord, _ := repo.GetOrder(ctx, orderID)
	if ord.Status == "PAID" {
		t.Errorf("AC-8: don khong duoc PAID tu inbox sai tien")
	}
	assertNoOrderPaid(t, repo, orderID)
	pending, _ := repo.GetPendingPaymentInbox(ctx, 10, 5)
	if len(pending) != 1 {
		t.Errorf("AC-8: inbox sai tien phai o lai pending (khong processed), con %d ban ghi pending", len(pending))
	}
}

// AC-8 (regression guard): doi soat dung order.TotalCents nen van khop => healed PAID.
func TestEV200_AC8_Reconcile_StillHealsPaidWithMatchingAmount(t *testing.T) {
	clock := fixedClock{currentTime: integrityNow}
	repo, registry, sbxGW, metrics, logger := setupReconcileTestEnv(clock)
	orderID := "ord-ac8-reconcile"
	repo.SeedOrder(domain.OrderView{
		ID: orderID, EventID: "evt-integrity", IdentityID: "user-integrity", Status: "PAYMENT_PENDING",
		TotalCents: integrityOrderTotal, Currency: "VND",
		CreatedAt: integrityNow.Add(-25 * time.Minute), UpdatedAt: integrityNow.Add(-20 * time.Minute),
	})
	repo.SeedPayment(domain.Payment{
		ID: "pay-ac8-rec", OrderID: orderID, Provider: domain.ProviderSandbox, ProviderTxnID: "sbx_txn_ac8",
		AmountCents: integrityOrderTotal, Currency: "VND", Status: domain.StatusPending,
		CreatedAt: integrityNow.Add(-20 * time.Minute),
	})
	sbxGW.SetQueryStatus(orderID, domain.StatusSucceeded)

	res, err := app.NewReconcileStaleOrdersUseCase(repo, registry, clock, metrics, logger).Execute(context.Background(), 10)
	if err != nil {
		t.Fatalf("reconcile loi: %v", err)
	}
	if res.HealedPaid != 1 {
		t.Errorf("AC-8: mong HealedPaid=1, nhan %+v", res)
	}
	ord, _ := repo.GetOrder(context.Background(), orderID)
	if ord.Status != "PAID" {
		t.Errorf("AC-8: mong PAID sau doi soat, nhan %s", ord.Status)
	}
}

// AC-4b: SUCCESS tren don PAID voi so tien sai => no-op AlreadyDone, khong loi, khong doi gi.
func TestEV200_AC4b_SuccessOnPaidOrder_WrongAmount_AlreadyDone(t *testing.T) {
	for _, st := range []string{"PAID", "ISSUED"} {
		st := st
		t.Run(st, func(t *testing.T) {
			repo := postgres.NewMemoryRepository()
			orderID := "ord-ac4b-" + strings.ToLower(st)
			integritySeed(repo, orderID, st, false)
			res, err := integrityWebhook(discardLogger(), repo).Execute(context.Background(), app.ProcessWebhookInput{
				Provider: domain.ProviderSandbox, Params: integrityParams(orderID, "SUCCESS", "1"),
			})
			if err != nil {
				t.Fatalf("AC-4b: don %s + SUCCESS sai tien phai la no-op, nhan loi %v", st, err)
			}
			if !res.AlreadyDone {
				t.Errorf("AC-4b: mong AlreadyDone=true, nhan %+v", res)
			}
			ord, _ := repo.GetOrder(context.Background(), orderID)
			if ord.Status != st {
				t.Errorf("don phai giu %s, nhan %s", st, ord.Status)
			}
			assertNoOrderPaid(t, repo, orderID)
		})
	}
}

// AC-4b: SUCCESS tren don CANCELLED => ErrOrderNotHeld (handler map 409).
func TestEV200_AC4b_SuccessOnCancelledOrder_ErrOrderNotHeld(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	integritySeed(repo, "ord-ac4b-cx", "CANCELLED", false)
	_, err := integrityWebhook(discardLogger(), repo).Execute(context.Background(), app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox, Params: integrityParams("ord-ac4b-cx", "SUCCESS", "50000000"),
	})
	if !errors.Is(err, domain.ErrOrderNotHeld) {
		t.Fatalf("AC-4b: mong ErrOrderNotHeld, nhan %v", err)
	}
}

// AC-4b + plan review 2a: FAILED cho don chua ton tai => luu payment_inbox (khong tao payment mo coi).
func TestEV200_AC4b_FailedForMissingOrder_StoredInInbox(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	res, err := integrityWebhook(discardLogger(), repo).Execute(context.Background(), app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox, Params: integrityParams("ord-not-yet", "FAILED", ""),
	})
	if err != nil {
		t.Fatalf("AC-4b: khong mong loi, nhan %v", err)
	}
	if !res.StoredInInbox {
		t.Errorf("AC-4b: FAILED cho don chua ton tai phai vao inbox, nhan %+v", res)
	}
	if _, perr := repo.GetPaymentByOrder(context.Background(), "ord-not-yet"); perr == nil {
		t.Errorf("khong duoc tao payment mo coi cho don chua ton tai")
	}
}

// Plan review 2b (regression guard): da co dong payment FAILED cung provider_txn_id, SUCCESS dung tien => PAID.
func TestEV200_PlanReview2b_SuccessAfterFailedRow_StillPaid(t *testing.T) {
	repo := postgres.NewMemoryRepository()
	orderID := "ord-2b"
	integritySeed(repo, orderID, "PAYMENT_PENDING", false)
	repo.SeedPayment(domain.Payment{
		ID: "pay-2b", OrderID: orderID, Provider: domain.ProviderSandbox, ProviderTxnID: "txn-" + orderID,
		AmountCents: integrityOrderTotal, Currency: "VND", Status: domain.StatusFailed,
	})
	res, err := integrityWebhook(discardLogger(), repo).Execute(context.Background(), app.ProcessWebhookInput{
		Provider: domain.ProviderSandbox, Params: integrityParams(orderID, "SUCCESS", "50000000"),
	})
	if err != nil || res.AlreadyDone {
		t.Fatalf("mong SUCCESS moi thanh cong, res=%+v err=%v", res, err)
	}
	ord, _ := repo.GetOrder(context.Background(), orderID)
	pay, _ := repo.GetPayment(context.Background(), "pay-2b")
	if ord.Status != "PAID" || pay.Status != domain.StatusSucceeded {
		t.Errorf("mong PAID/SUCCEEDED, nhan %s/%s", ord.Status, pay.Status)
	}
}
