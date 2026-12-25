package worker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	gatewayadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

type fakeLister struct {
	ids []string
	err error
}

func (f fakeLister) ListCancelledEventsWithRefundableOrders(context.Context, int) ([]string, error) {
	return f.ids, f.err
}

// mapRefunder: ket qua/loi theo event_id, ghi lai cac su kien da goi.
type mapRefunder struct {
	mu    sync.Mutex
	errs  map[string]error
	calls []string
}

func (m *mapRefunder) Execute(_ context.Context, in app.RefundCancelledEventInput) (app.RefundCancelledEventOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, in.EventID)
	return app.RefundCancelledEventOutput{EventID: in.EventID, TotalOrders: 1, RefundedCount: 1}, m.errs[in.EventID]
}

func TestRefundSweeper_LoiMotSuKienKhongChanSuKienKhac(t *testing.T) {
	r := &mapRefunder{errs: map[string]error{"ev-1": errors.New("db tam mat")}}
	NewRefundSweeper(fakeLister{ids: []string{"ev-1", "ev-2"}}, r, RefundSweeperConfig{}, discardLog()).Sweep(context.Background())
	if len(r.calls) != 2 || r.calls[0] != "ev-1" || r.calls[1] != "ev-2" {
		t.Fatalf("calls = %v, muon [ev-1 ev-2]", r.calls)
	}
}

func TestRefundSweeper_LiechKeLoiThiKhongGoi(t *testing.T) {
	r := &mapRefunder{}
	NewRefundSweeper(fakeLister{err: errors.New("db")}, r, RefundSweeperConfig{}, discardLog()).Sweep(context.Background())
	if len(r.calls) != 0 {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestRefundSweeper_CauHinhMacDinh(t *testing.T) {
	s := NewRefundSweeper(fakeLister{}, &mapRefunder{}, RefundSweeperConfig{}, discardLog())
	if s.cfg != DefaultRefundSweeperConfig() {
		t.Fatalf("cfg = %+v", s.cfg)
	}
}

func TestRefundSweeper_RunDungKhiHuyContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &mapRefunder{}
	s := NewRefundSweeper(fakeLister{ids: []string{"ev-1"}}, r, RefundSweeperConfig{Interval: time.Millisecond}, discardLog())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		r.mu.Lock()
		n := len(r.calls)
		r.mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run tra %v, muon context.Canceled", err)
	}
}

// countingGateway dem so lan goi RefundPayment theo don; cham lai de cac tien trinh chen nhau.
type countingGateway struct {
	*gatewayadapter.SandboxGateway
	mu    sync.Mutex
	calls map[string]int
	delay time.Duration
}

func (g *countingGateway) RefundPayment(ctx context.Context, req domain.PaymentRefundRequest) (domain.PaymentRefundResult, error) {
	g.mu.Lock()
	g.calls[req.OrderID]++
	g.mu.Unlock()
	time.Sleep(g.delay)
	return g.SandboxGateway.RefundPayment(ctx, req)
}

func newCountingSetup(t *testing.T) (*postgres.MemoryRepository, *countingGateway, *app.RefundCancelledEventUseCase) {
	t.Helper()
	repo := postgres.NewMemoryRepository()
	gw := &countingGateway{SandboxGateway: gatewayadapter.NewSandboxGateway(gatewayadapter.SandboxModeSuccess), calls: map[string]int{}}
	reg := gatewayadapter.NewRegistry(domain.ProviderSandbox, []string{"sandbox"})
	reg.Register(gw)
	return repo, gw, app.NewRefundCancelledEventUseCase(repo, reg, nil, discardLog())
}

// EV-154 dau-cuoi: thanh toan thanh cong SAU khi su kien da huy (webhook muon) -> don REFUNDING, khong
// order.paid; don PAID con sot (consumer het luot) -> sweeper hoan ca hai, moi don dung mot lan goi cong.
func TestRefundSweeper_DauCuoi_DonThanhToanMuonVaDonConSot(t *testing.T) {
	ctx := context.Background()
	repo, gw, uc := newCountingSetup(t)
	eventID := uuid.NewString()
	repo.SeedEventStatus(eventID, domain.EventStatusCancelled)

	repo.SeedOrder(domain.OrderView{ID: "ord-late", EventID: eventID, Status: "PAYMENT_PENDING", TotalCents: 7000, Currency: "VND",
		CreatedAt: time.Now().Add(-time.Hour)})
	repo.SeedPayment(domain.Payment{ID: "pay-late", OrderID: "ord-late", Provider: domain.ProviderSandbox, AmountCents: 7000,
		Currency: "VND", Status: domain.StatusPending})
	res, err := repo.ProcessPaymentSuccessTx(ctx, domain.ProcessWebhookParams{
		OrderID: "ord-late", PaymentID: "pay-late", Provider: domain.ProviderSandbox, ProviderTxnID: "txn-late", AmountCents: 7000,
	})
	if err != nil || !res.RefundRequired {
		t.Fatalf("webhook muon: res=%+v err=%v", res, err)
	}

	repo.SeedOrder(domain.OrderView{ID: "ord-left", EventID: eventID, Status: "ISSUED", TotalCents: 9000, Currency: "VND",
		CreatedAt: time.Now().Add(-2 * time.Hour)})
	repo.SeedPayment(domain.Payment{ID: "pay-left", OrderID: "ord-left", Provider: domain.ProviderSandbox, ProviderTxnID: "txn-left",
		AmountCents: 9000, Currency: "VND", Status: domain.StatusSucceeded})

	NewRefundSweeper(repo, uc, RefundSweeperConfig{}, discardLog()).Sweep(ctx)

	for _, id := range []string{"ord-late", "ord-left"} {
		if o, _ := repo.GetOrder(ctx, id); o.Status != "REFUNDED" {
			t.Fatalf("%s status = %s, muon REFUNDED", id, o.Status)
		}
		if gw.calls[id] != 1 {
			t.Fatalf("%s goi cong %d lan, muon 1", id, gw.calls[id])
		}
	}
	if ids, _ := repo.ListCancelledEventsWithRefundableOrders(ctx, 10); len(ids) != 0 {
		t.Fatalf("con su kien can hoan: %v", ids)
	}
	for _, e := range repo.GetOutboxEvents() {
		if e["routing_key"] == "order.paid" {
			t.Fatal("khong duoc phat order.paid cho su kien da huy")
		}
	}
}

// EV-154: consumer, sweeper va mot lan goi tay chay DONG THOI tren cung su kien: lease bao dam moi don
// chi goi cong hoan tien dung mot lan (chay voi -race).
func TestRefund_DongThoi_MoiDonGoiCongDungMotLan(t *testing.T) {
	ctx := context.Background()
	repo, gw, uc := newCountingSetup(t)
	gw.delay = 2 * time.Millisecond
	eventID := uuid.NewString()
	repo.SeedEventStatus(eventID, domain.EventStatusCancelled)
	const n = 30
	base := time.Now().Add(-time.Hour)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("ord-%02d", i)
		repo.SeedOrder(domain.OrderView{ID: id, EventID: eventID, Status: "ISSUED", TotalCents: 1000, Currency: "VND",
			CreatedAt: base.Add(time.Duration(i) * time.Second)})
		repo.SeedPayment(domain.Payment{ID: "pay-" + id, OrderID: id, Provider: domain.ProviderSandbox, ProviderTxnID: "txn-" + id,
			AmountCents: 1000, Currency: "VND", Status: domain.StatusSucceeded})
	}

	handler := NewEventCancelledHandler(uc, discardLog())
	handler.batchSize = 7
	sweeper := NewRefundSweeper(repo, uc, RefundSweeperConfig{BatchSize: 5}, discardLog())

	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); _ = handler.Handle(ctx, cancelledDelivery(eventID, 1)) }()
	go func() { defer wg.Done(); sweeper.Sweep(ctx) }()
	go func() {
		defer wg.Done()
		_, _ = uc.Execute(ctx, app.RefundCancelledEventInput{EventID: eventID, BatchSize: 4})
	}()
	wg.Wait()
	// Vong don cuoi (nhu lan retry/vong sweeper sau) cho don bi bo qua vi ben khac dang giu luc do.
	sweeper.Sweep(ctx)

	for i := 0; i < n; i++ {
		id := fmt.Sprintf("ord-%02d", i)
		if o, _ := repo.GetOrder(ctx, id); o.Status != "REFUNDED" {
			t.Fatalf("%s status = %s, muon REFUNDED", id, o.Status)
		}
		if gw.calls[id] != 1 {
			t.Fatalf("%s goi cong hoan tien %d lan, muon dung 1", id, gw.calls[id])
		}
	}
}
