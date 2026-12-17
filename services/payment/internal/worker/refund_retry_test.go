package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	gatewayadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
	"github.com/eventflow/eventflow/services/payment/internal/port"
)

// testClock la dong ho chung cho repo (lease, moc thu lai) va use case (so moc thu lai).
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// failingSuccessRepo lam ProcessRefundSuccessTx loi n lan dau (mat ket noi DB sau khi cong da hoan).
type failingSuccessRepo struct {
	*postgres.MemoryRepository
	failures int
}

func (r *failingSuccessRepo) ProcessRefundSuccessTx(ctx context.Context, p domain.ProcessRefundParams) (domain.ProcessRefundResult, error) {
	if r.failures > 0 {
		r.failures--
		return domain.ProcessRefundResult{}, errors.New("pgbouncer: query_wait_timeout")
	}
	return r.MemoryRepository.ProcessRefundSuccessTx(ctx, p)
}

type retrySetup struct {
	repo    *postgres.MemoryRepository
	gw      *countingGateway
	clock   *testClock
	eventID string
}

func newRetrySetup(t *testing.T, mode gatewayadapter.SandboxMode) *retrySetup {
	t.Helper()
	clock := &testClock{t: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)}
	repo := postgres.NewMemoryRepository()
	repo.SetClock(clock.Now)
	gw := &countingGateway{SandboxGateway: gatewayadapter.NewSandboxGateway(mode), calls: map[string]int{}}
	s := &retrySetup{repo: repo, gw: gw, clock: clock, eventID: uuid.NewString()}
	repo.SeedEventStatus(s.eventID, domain.EventStatusCancelled)
	return s
}

func (s *retrySetup) useCase(repo port.PaymentRepository) *app.RefundCancelledEventUseCase {
	reg := gatewayadapter.NewRegistry(domain.ProviderSandbox, []string{"sandbox"})
	reg.Register(s.gw)
	return app.NewRefundCancelledEventUseCase(repo, reg, s.clock, discardLog())
}

func (s *retrySetup) seed(id, status string, createdAgo time.Duration) {
	s.repo.SeedOrder(domain.OrderView{ID: id, EventID: s.eventID, Status: status, TotalCents: 5000, Currency: "VND",
		CreatedAt: s.clock.Now().Add(-createdAgo)})
	s.repo.SeedPayment(domain.Payment{ID: "pay-" + id, OrderID: id, Provider: domain.ProviderSandbox, ProviderTxnID: "txn-" + id,
		AmountCents: 5000, Currency: "VND", Status: domain.StatusSucceeded})
}

func (s *retrySetup) status(t *testing.T, id string) string {
	t.Helper()
	o, err := s.repo.GetOrder(context.Background(), id)
	if err != nil {
		t.Fatalf("GetOrder %s: %v", id, err)
	}
	return o.Status
}

// Muc 1: cong da hoan nhung transaction ghi REFUNDED loi. Lease het han, lan sau (sweeper) phai ghi DB ma
// KHONG goi cong lan hai. Truoc khi sua: lan sau goi cong lan nua (hoan tien hai lan).
func TestRefund_GhiDBLoiSauKhiCongDaHoan_KhongGoiCongLanHai(t *testing.T) {
	ctx := context.Background()
	s := newRetrySetup(t, gatewayadapter.SandboxModeSuccess)
	s.seed("ord-1", "ISSUED", time.Hour)
	repo := &failingSuccessRepo{MemoryRepository: s.repo, failures: 1}
	uc := s.useCase(repo)

	out, err := uc.Execute(ctx, app.RefundCancelledEventInput{EventID: s.eventID})
	if err != nil || out.FailedCount != 1 || out.RefundedCount != 0 {
		t.Fatalf("lan 1: out=%+v err=%v, muon 1 don loi", out, err)
	}
	if got := s.status(t, "ord-1"); got != "REFUNDING" {
		t.Fatalf("lan 1: status = %s, muon REFUNDING", got)
	}

	// Lease 2 phut het; sweeper vong sau nhat lai don.
	s.clock.advance(3 * time.Minute)
	NewRefundSweeper(s.repo, uc, RefundSweeperConfig{}, discardLog()).Sweep(ctx)

	if got := s.status(t, "ord-1"); got != "REFUNDED" {
		t.Fatalf("sau sweeper: status = %s, muon REFUNDED", got)
	}
	if n := s.gw.calls["ord-1"]; n != 1 {
		t.Fatalf("goi cong hoan tien %d lan, muon dung 1", n)
	}
	if attempts, _ := s.repo.RefundAttempts("ord-1"); attempts != 0 {
		t.Fatalf("loi ghi DB khong phai cong tu choi, refund_attempts = %d, muon 0", attempts)
	}
}

// Muc 2: cong tu choi vinh vien. Sweeper khong goi cong moi 2 phut mai mai: cho moc thu lai gian dan va ngung
// sau domain.MaxAutoRefundAttempts lan. Goi tay (Ops) van thu duoc.
func TestRefundSweeper_CongTuChoiVinhVien_GianDanRoiNgung(t *testing.T) {
	ctx := context.Background()
	s := newRetrySetup(t, gatewayadapter.SandboxModeFail)
	s.seed("ord-1", "ISSUED", time.Hour)
	uc := s.useCase(s.repo)
	sweeper := NewRefundSweeper(s.repo, uc, RefundSweeperConfig{}, discardLog())

	sweeper.Sweep(ctx)
	if n := s.gw.calls["ord-1"]; n != 1 {
		t.Fatalf("vong 1 goi cong %d lan, muon 1", n)
	}
	attempts, retryAfter := s.repo.RefundAttempts("ord-1")
	if attempts != 1 || !retryAfter.Equal(s.clock.Now().Add(2*time.Minute)) {
		t.Fatalf("sau lan loi 1: attempts=%d retry_after=%v, muon 1 va +2 phut", attempts, retryAfter)
	}

	// Chua toi moc: sweeper khong goi cong.
	s.clock.advance(time.Minute)
	sweeper.Sweep(ctx)
	if n := s.gw.calls["ord-1"]; n != 1 {
		t.Fatalf("chua toi moc thu lai ma goi cong %d lan", n)
	}

	// Moc gian dan 2, 4, 8, 16, 32, 60, 60... phut; qua moc thi thu lai, toi so lan toi da thi ngung.
	wantBackoff := []time.Duration{4, 8, 16, 32, 60, 60, 60}
	for i := 2; i <= domain.MaxAutoRefundAttempts; i++ {
		_, retryAfter = s.repo.RefundAttempts("ord-1")
		s.clock.advance(retryAfter.Sub(s.clock.Now()))
		sweeper.Sweep(ctx)
		attempts, next := s.repo.RefundAttempts("ord-1")
		if attempts != i || s.gw.calls["ord-1"] != i {
			t.Fatalf("lan %d: attempts=%d goi cong=%d", i, attempts, s.gw.calls["ord-1"])
		}
		if want := wantBackoff[i-2] * time.Minute; next.Sub(s.clock.Now()) != want {
			t.Fatalf("lan %d: cho %v, muon %v", i, next.Sub(s.clock.Now()), want)
		}
	}

	s.clock.advance(24 * time.Hour)
	sweeper.Sweep(ctx)
	if n := s.gw.calls["ord-1"]; n != domain.MaxAutoRefundAttempts {
		t.Fatalf("het luot tu dong ma sweeper van goi cong (%d lan)", n)
	}
	if ids, _ := s.repo.ListCancelledEventsWithRefundableOrders(ctx, 10); len(ids) != 0 {
		t.Fatalf("su kien chi con don het luot van duoc liet ke: %v", ids)
	}

	// Ops goi tay: khong bi gioi han tu dong.
	if _, err := uc.Execute(ctx, app.RefundCancelledEventInput{EventID: s.eventID}); err != nil {
		t.Fatalf("goi tay: %v", err)
	}
	if n := s.gw.calls["ord-1"]; n != domain.MaxAutoRefundAttempts+1 {
		t.Fatalf("goi tay phai thu lai cong, goi %d lan", n)
	}
}

// Muc 2: lo day don dang cho moc thu lai khong che mat don REFUNDING moi (thanh toan muon) phia sau.
func TestRefundSweeper_DonChoThuLaiKhongCheDonMoi(t *testing.T) {
	ctx := context.Background()
	s := newRetrySetup(t, gatewayadapter.SandboxModeFail)
	s.seed("ord-fail-1", "ISSUED", 3*time.Hour)
	s.seed("ord-fail-2", "ISSUED", 2*time.Hour)
	uc := s.useCase(s.repo)
	sweeper := NewRefundSweeper(s.repo, uc, RefundSweeperConfig{BatchSize: 2}, discardLog())
	sweeper.Sweep(ctx) // hai don loi, cho moc thu lai

	// Don thanh toan muon: REFUNDING, chua thu lan nao; tao sau nen tung xep sau hai don loi.
	s.seed("ord-late", "REFUNDING", time.Hour)
	s.gw.SetMode(gatewayadapter.SandboxModeSuccess)
	sweeper.Sweep(ctx)

	if got := s.status(t, "ord-late"); got != "REFUNDED" {
		t.Fatalf("don thanh toan muon status = %s, muon REFUNDED", got)
	}
	if s.gw.calls["ord-fail-1"] != 1 || s.gw.calls["ord-fail-2"] != 1 {
		t.Fatalf("don dang cho moc bi goi lai: %v", s.gw.calls)
	}
}

// Muc 4: chi con don ben khac (Ops, sweeper) dang giu lease thi consumer ack, khong retry roi vao DLQ.
func TestEventCancelled_ChiConDonBenKhacGiuThiAck(t *testing.T) {
	ctx := context.Background()
	s := newRetrySetup(t, gatewayadapter.SandboxModeSuccess)
	s.seed("ord-done", "ISSUED", 2*time.Hour)
	s.seed("ord-held", "REFUNDING", time.Hour)
	s.repo.ClaimRefundForTest("ord-held", s.clock.Now().Add(time.Minute))

	h := NewEventCancelledHandler(s.useCase(s.repo), discardLog())
	if err := h.Handle(ctx, cancelledDelivery(s.eventID, 1)); err != nil {
		t.Fatalf("Handle = %v, muon nil (ben khac dang hoan don con lai)", err)
	}
	if got := s.status(t, "ord-done"); got != "REFUNDED" {
		t.Fatalf("ord-done status = %s", got)
	}
	if s.gw.calls["ord-held"] != 0 {
		t.Fatal("khong duoc goi cong cho don ben khac dang giu")
	}
}

// Muc 4: con don loi thi van retry nhu cu, du co don ben khac dang giu.
func TestEventCancelled_ConDonLoiVaDonBenKhacGiuThiRetry(t *testing.T) {
	r := &scriptedRefunder{outs: []app.RefundCancelledEventOutput{{TotalOrders: 2, FailedCount: 1, InProgressCount: 1}}}
	h := NewEventCancelledHandler(r, discardLog())
	if err := h.Handle(context.Background(), cancelledDelivery(uuid.NewString(), 1)); err == nil {
		t.Fatal("con don loi phai tra loi de retry")
	}
}
