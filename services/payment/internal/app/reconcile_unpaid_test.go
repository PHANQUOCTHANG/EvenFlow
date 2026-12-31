package app_test

import (
	"context"
	"testing"
	"time"

	gatewayadapter "github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

// reconcileUnpaid chay doi soat voi CONG THAT (khong mock ket qua tra cuu) cho mot don da mo trang thanh toan
// roi bo do: khong co webhook nao, khong ai tra tien.
func reconcileUnpaid(t *testing.T, provider domain.Provider, paymentStatus domain.PaymentStatus, age time.Duration) (*postgres.MemoryRepository, domain.ReconciliationResult) {
	t.Helper()
	clock := fixedClock{currentTime: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)}
	repo, registry, _, metrics, logger := setupReconcileTestEnv(clock)
	registry.Register(gatewayadapter.NewVNPayGateway(gatewayadapter.VNPayConfig{TmnCode: "T", HashSecret: "S"}))
	registry.Register(gatewayadapter.NewMoMoGateway(gatewayadapter.MoMoConfig{PartnerCode: "P", AccessKey: "A", SecretKey: "S"}))
	registry.Register(gatewayadapter.NewStripeGateway(gatewayadapter.StripeConfig{SecretKey: "S"}))

	at := clock.currentTime.Add(-age)
	repo.SeedOrder(domain.OrderView{ID: "ord-unpaid", EventID: "evt-1", IdentityID: "user-1", Status: "PAYMENT_PENDING",
		TotalCents: 200000, Currency: "VND", CreatedAt: at, UpdatedAt: at})
	repo.SeedPayment(domain.Payment{ID: "pay-unpaid", OrderID: "ord-unpaid", Provider: provider, ProviderTxnID: "txn-unpaid",
		AmountCents: 200000, Currency: "VND", Status: paymentStatus, CreatedAt: at})

	res, err := app.NewReconcileStaleOrdersUseCase(repo, registry, clock, metrics, logger).Execute(context.Background(), 50)
	if err != nil {
		t.Fatal(err)
	}
	return repo, res
}

// Don chua tra tien khong bao gio duoc thanh PAID, du bo do bao lau, o moi cong thanh toan.
func TestReconcile_DonChuaTraTien_KhongBaoGioPaid(t *testing.T) {
	for _, provider := range []domain.Provider{domain.ProviderSandbox, domain.ProviderVNPay, domain.ProviderMoMo, domain.ProviderStripe} {
		for _, paymentStatus := range []domain.PaymentStatus{domain.StatusPending, domain.StatusFailed} {
			for _, age := range []time.Duration{16 * time.Minute, 48 * time.Hour} {
				t.Run(string(provider)+"/"+string(paymentStatus)+"/"+age.String(), func(t *testing.T) {
					repo, res := reconcileUnpaid(t, provider, paymentStatus, age)
					if o, _ := repo.GetOrder(context.Background(), "ord-unpaid"); o.Status == "PAID" || res.HealedPaid != 0 {
						t.Errorf("VE MIEN PHI: don = %s, res = %+v", o.Status, res)
					}
					for _, ev := range repo.GetOutboxEvents() {
						if ev["routing_key"] == "order.paid" {
							t.Error("khong duoc phat order.paid (se phat ve)")
						}
					}
				})
			}
		}
	}
}

// Sandbox khong co he thong ben ngoai: khong co webhook thanh cong nghia la chua tra -> huy va tra kho (AC-4).
func TestReconcile_SandboxChuaTra_HuyNgay(t *testing.T) {
	repo, res := reconcileUnpaid(t, domain.ProviderSandbox, domain.StatusPending, 16*time.Minute)
	if o, _ := repo.GetOrder(context.Background(), "ord-unpaid"); o.Status != "CANCELLED" || res.HealedCancelled != 1 {
		t.Fatalf("don = %s res = %+v, muon CANCELLED", o.Status, res)
	}
}

// Cong that chua tra cuu duoc: khach co the da tra tien nen giu don cho webhook, chi huy sau han chot 24 gio
// de don khong ket mai (BR-O3 chan khach mua lai).
func TestReconcile_CongKhongTraCuuDuoc_GiuRoiHuySauHanChot(t *testing.T) {
	for _, provider := range []domain.Provider{domain.ProviderVNPay, domain.ProviderMoMo, domain.ProviderStripe} {
		for _, tt := range []struct {
			age  time.Duration
			want string
		}{
			{16 * time.Minute, "PAYMENT_PENDING"},
			{24*time.Hour - time.Second, "PAYMENT_PENDING"},
			{24 * time.Hour, "CANCELLED"},
		} {
			t.Run(string(provider)+"/"+tt.age.String(), func(t *testing.T) {
				repo, res := reconcileUnpaid(t, provider, domain.StatusPending, tt.age)
				if o, _ := repo.GetOrder(context.Background(), "ord-unpaid"); o.Status != tt.want {
					t.Fatalf("don = %s res = %+v, muon %s", o.Status, res, tt.want)
				}
			})
		}
	}
}

// Loi mang tam thoi KHONG phai "khong ho tro tra cuu": khong duoc huy du da qua han chot (AC-5).
func TestReconcile_LoiMang_KhongHuyDuQuaHanChot(t *testing.T) {
	old := staleOrder(domain.ProviderVNPay)
	old.CreatedAt, old.UpdatedAt = reconNow.Add(-72*time.Hour), reconNow.Add(-72*time.Hour)
	repo := reconRepo(old)
	repo.cancelTx = func(domain.CancelOrderParams) (domain.CancelOrderResult, error) {
		t.Error("khong duoc huy don khi cong chi loi tam thoi")
		return domain.CancelOrderResult{}, nil
	}
	res, err := reconUC(repo, queryGW(domain.PaymentQueryResult{}, domain.ErrGatewayCommunication), nil).Execute(context.Background(), 10)
	if err != nil || res.Skipped != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
