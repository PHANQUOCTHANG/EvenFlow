package worker

import (
	"context"
	"errors"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

func seedLate(repo *postgres.MemoryRepository, id, status string) {
	repo.SeedOrder(domain.OrderView{ID: id, EventID: "ev-live", Status: status, TotalCents: 5000, Currency: "VND"})
	repo.SeedPayment(domain.Payment{ID: "pay-" + id, OrderID: id, Provider: domain.ProviderSandbox,
		ProviderTxnID: "txn-" + id, AmountCents: 5000, Currency: "VND", Status: domain.StatusSucceeded})
}

// EV-151: su kien DANG BAN co mot don het ve (REFUNDING). Sweeper hoan dung don do, dung mot lan, va
// khong duoc dung toi don PAID/ISSUED cua khach khac.
func TestRefundSweeper_DonHetVe_KhongDungDonKhac(t *testing.T) {
	ctx := context.Background()
	repo, gw, uc := newCountingSetup(t)
	seedLate(repo, "ord-late", "REFUNDING")
	seedLate(repo, "ord-paid", "PAID")
	seedLate(repo, "ord-issued", "ISSUED")

	s := NewRefundSweeper(repo, uc, RefundSweeperConfig{}, discardLog()).WithUnfulfillable(uc)
	s.Sweep(ctx)
	s.Sweep(ctx)

	for id, want := range map[string]string{"ord-late": "REFUNDED", "ord-paid": "PAID", "ord-issued": "ISSUED"} {
		if o, _ := repo.GetOrder(ctx, id); o.Status != want {
			t.Errorf("%s = %s, muon %s", id, o.Status, want)
		}
	}
	if gw.calls["ord-late"] != 1 || len(gw.calls) != 1 {
		t.Errorf("goi cong hoan tien = %v, muon chi ord-late mot lan", gw.calls)
	}
}

// Cong loi: don giu REFUNDING de vong sau thu lai, khong mat.
func TestRefundSweeper_DonHetVe_CongLoiThiThuLai(t *testing.T) {
	ctx := context.Background()
	repo, gw, uc := newCountingSetup(t)
	seedLate(repo, "ord-late", "REFUNDING")
	s := NewRefundSweeper(repo, uc, RefundSweeperConfig{}, discardLog()).WithUnfulfillable(uc)

	gw.SetRefundStatus("ord-late", domain.StatusFailed)
	s.Sweep(ctx)
	if o, _ := repo.GetOrder(ctx, "ord-late"); o.Status != "REFUNDING" {
		t.Fatalf("sau khi cong loi: %s, muon REFUNDING", o.Status)
	}
	gw.SetRefundStatus("ord-late", domain.StatusRefunded)
	s.Sweep(ctx)
	if o, _ := repo.GetOrder(ctx, "ord-late"); o.Status != "REFUNDED" {
		t.Fatalf("vong sau: %s, muon REFUNDED", o.Status)
	}
}

type errUnfulfillable struct{ calls int }

func (e *errUnfulfillable) ExecuteUnfulfillable(context.Context, int) (app.RefundCancelledEventOutput, error) {
	e.calls++
	return app.RefundCancelledEventOutput{}, errors.New("db loi")
}

// Loi khi hoan don het ve khong duoc chan phan hoan tien su kien da huy.
func TestRefundSweeper_DonHetVeLoi_VanHoanSuKienHuy(t *testing.T) {
	r := &mapRefunder{}
	u := &errUnfulfillable{}
	NewRefundSweeper(fakeLister{ids: []string{"ev-1"}}, r, RefundSweeperConfig{}, discardLog()).
		WithUnfulfillable(u).Sweep(context.Background())
	if u.calls != 1 || len(r.calls) == 0 {
		t.Fatalf("don het ve goi %d lan, su kien huy goi %d lan", u.calls, len(r.calls))
	}
}
