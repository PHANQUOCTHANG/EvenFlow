//go:build integration

package postgresadapter_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	postgresadapter "github.com/eventflow/eventflow/services/ticketing/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/ticketing/internal/domain"
	"github.com/eventflow/eventflow/services/ticketing/internal/port"
)

// holdFor tao mot hold that qua PersistHold (tru kho + don HELD + outbox cung transaction).
func holdFor(t *testing.T, repo *postgresadapter.Repository, fix testFixture, bucket, qty int) (port.HoldView, string) {
	t.Helper()
	holdID := domain.NewID()
	out, err := repo.PersistHold(context.Background(), port.PersistHoldParams{
		EventID: fix.EventID, TicketTypeID: fix.TicketTypeID, IdentityID: fix.IdentityID,
		HoldID: holdID, Bucket: bucket, Quantity: qty, UnitCents: 500000,
		ExpiresAt: time.Now().Add(10 * time.Minute), MaxPerIdentity: 4,
	})
	if err != nil {
		t.Fatalf("PersistHold: %v", err)
	}
	return out, holdID
}

func availableOf(t *testing.T, pool *pgxpool.Pool, fix testFixture, bucket int) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT available FROM ticket_inventory WHERE ticket_type_id = $1::uuid AND bucket = $2`,
		fix.TicketTypeID, bucket).Scan(&n); err != nil {
		t.Fatalf("doc available: %v", err)
	}
	return n
}

func countOutbox(t *testing.T, pool *pgxpool.Pool, orderID, routingKey string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM outbox_events WHERE aggregate_id = $1::uuid AND routing_key = $2`,
		orderID, routingKey).Scan(&n); err != nil {
		t.Fatalf("dem outbox: %v", err)
	}
	return n
}

func TestGetOrder_DonCuaKhachKemItemVaThanhToan(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	hv, _ := holdFor(t, repo, fix, 3, 2)

	v, err := repo.GetOrder(ctx, hv.OrderID, fix.IdentityID)
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if v.OrderID != hv.OrderID || v.EventID != fix.EventID || v.Status != "HELD" {
		t.Errorf("don = %+v", v)
	}
	if v.TotalCents != 1000000 || v.EventTitle != "Integration Test Event" {
		t.Errorf("tong tien/tieu de sai: %+v", v)
	}
	if v.HoldID != hv.HoldID {
		t.Errorf("HoldID = %q, muon hold dang song %q", v.HoldID, hv.HoldID)
	}
	if len(v.Items) != 1 || v.Items[0].Quantity != 2 || v.Items[0].UnitCents != 500000 || v.Items[0].TierName != "VIP" {
		t.Errorf("items = %+v", v.Items)
	}
	if v.PaidAt != nil || v.PaymentProvider != "" || v.PaymentFailed {
		t.Errorf("chua co payment ma view co: %+v", v)
	}

	// Payment that bai roi payment thanh cong: PaidAt co, provider la payment moi nhat.
	if _, err := pool.Exec(ctx, `INSERT INTO payments (order_id, provider, provider_txn_id, amount_cents, status, created_at)
		VALUES ($1::uuid, 'vnpay', 'tx-fail', 1000000, 'FAILED', now() - interval '2 minutes')`, hv.OrderID); err != nil {
		t.Fatal(err)
	}
	v, err = repo.GetOrder(ctx, hv.OrderID, fix.IdentityID)
	if err != nil {
		t.Fatal(err)
	}
	if !v.PaymentFailed || v.PaymentProvider != "vnpay" || v.PaidAt != nil {
		t.Errorf("sau payment FAILED: %+v", v)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO payments (order_id, provider, provider_txn_id, amount_cents, status)
		VALUES ($1::uuid, 'momo', 'tx-ok', 1000000, 'SUCCEEDED')`, hv.OrderID); err != nil {
		t.Fatal(err)
	}
	v, err = repo.GetOrder(ctx, hv.OrderID, fix.IdentityID)
	if err != nil {
		t.Fatal(err)
	}
	if v.PaidAt == nil || v.PaymentFailed || v.PaymentProvider != "momo" {
		t.Errorf("sau payment SUCCEEDED: %+v", v)
	}
}

func TestGetOrder_KhongLoRaDonCuaNguoiKhac(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	hv, _ := holdFor(t, repo, fix, 1, 1)
	other := uuid.NewString()

	for name, c := range map[string][2]string{
		"nguoi khac":   {hv.OrderID, other},
		"don la":       {uuid.NewString(), fix.IdentityID},
		"order sai id": {"not-a-uuid", fix.IdentityID},
		"identity sai": {hv.OrderID, "zzz"},
	} {
		if _, err := repo.GetOrder(ctx, c[0], c[1]); !errors.Is(err, domain.ErrOrderNotFound) {
			t.Errorf("%s: err = %v, muon ErrOrderNotFound", name, err)
		}
	}
}

func TestOrderOwnedBy(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	hv, _ := holdFor(t, repo, fix, 1, 1)

	cases := []struct {
		name, order, identity string
		want                  bool
	}{
		{"chu don", hv.OrderID, fix.IdentityID, true},
		{"nguoi khac", hv.OrderID, uuid.NewString(), false},
		{"don khong ton tai", uuid.NewString(), fix.IdentityID, false},
		{"id sai dinh dang", "abc", fix.IdentityID, false},
		{"identity sai dinh dang", hv.OrderID, "abc", false},
	}
	for _, c := range cases {
		got, err := repo.OrderOwnedBy(ctx, c.order, c.identity)
		if err != nil || got != c.want {
			t.Errorf("%s: got (%v, %v), muon %v", c.name, got, err, c.want)
		}
	}
}

func TestCancelHold_TraKhoMotLanVaGhiOutbox(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	const bucket = 4
	hv, holdID := holdFor(t, repo, fix, bucket, 3)
	if got := availableOf(t, pool, fix, bucket); got != 7 {
		t.Fatalf("available sau hold = %d, muon 7", got)
	}

	res, err := repo.CancelHold(ctx, holdID, fix.IdentityID) // id hex 32 ky tu cua Redis
	if err != nil {
		t.Fatalf("CancelHold: %v", err)
	}
	if !res.Cancelled || res.EventID != fix.EventID {
		t.Fatalf("ket qua = %+v", res)
	}
	if got := availableOf(t, pool, fix, bucket); got != 10 {
		t.Errorf("available sau huy = %d, muon 10", got)
	}
	var status string
	var releasedAt *time.Time
	_ = pool.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1::uuid`, hv.OrderID).Scan(&status)
	_ = pool.QueryRow(ctx, `SELECT released_at FROM seat_holds WHERE id = $1::uuid`, hv.HoldID).Scan(&releasedAt)
	if status != "CANCELLED" || releasedAt == nil {
		t.Errorf("don = %s, released_at = %v", status, releasedAt)
	}
	if n := countOutbox(t, pool, hv.OrderID, "ticketing.hold.cancelled"); n != 1 {
		t.Errorf("outbox hold.cancelled = %d, muon 1", n)
	}

	// BR-O7: goi lai khong tra kho lan nua, khong ghi outbox them.
	res, err = repo.CancelHold(ctx, hv.HoldID, fix.IdentityID)
	if err != nil || res.Cancelled {
		t.Fatalf("goi lai = %+v, %v; muon thanh cong Cancelled=false", res, err)
	}
	if got := availableOf(t, pool, fix, bucket); got != 10 {
		t.Errorf("kho bi cong hai lan: %d", got)
	}
	if n := countOutbox(t, pool, hv.OrderID, "ticketing.hold.cancelled"); n != 1 {
		t.Errorf("outbox bi ghi lai: %d", n)
	}
}

func TestCancelHold_TuChoiNguoiKhacIdSaiVaDonDaThanhToan(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	const bucket = 6
	hv, _ := holdFor(t, repo, fix, bucket, 2)

	if _, err := repo.CancelHold(ctx, hv.HoldID, uuid.NewString()); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("nguoi khac: %v", err)
	}
	if _, err := repo.CancelHold(ctx, uuid.NewString(), fix.IdentityID); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("hold la: %v", err)
	}
	if _, err := repo.CancelHold(ctx, "xyz", fix.IdentityID); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("hold id sai: %v", err)
	}
	if _, err := repo.CancelHold(ctx, hv.HoldID, "xyz"); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("identity sai: %v", err)
	}
	if got := availableOf(t, pool, fix, bucket); got != 8 {
		t.Fatalf("tu choi khong duoc dung kho: available = %d, muon 8", got)
	}

	// Don da thanh toan (PAYMENT_PENDING) khong huy duoc, kho va don giu nguyen.
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'PAYMENT_PENDING' WHERE id = $1::uuid`, hv.OrderID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CancelHold(ctx, hv.HoldID, fix.IdentityID); !errors.Is(err, domain.ErrHoldNotCancellable) {
		t.Errorf("PAYMENT_PENDING: %v, muon ErrHoldNotCancellable", err)
	}
	if got := availableOf(t, pool, fix, bucket); got != 8 {
		t.Errorf("available = %d, muon 8", got)
	}
	var status string
	_ = pool.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1::uuid`, hv.OrderID).Scan(&status)
	if status != "PAYMENT_PENDING" {
		t.Errorf("don bi doi: %s", status)
	}
	if n := countOutbox(t, pool, hv.OrderID, "ticketing.hold.cancelled"); n != 0 {
		t.Errorf("outbox ghi khi tu choi: %d", n)
	}

	// Hold da consumed (don PAID) cung khong huy duoc.
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'PAID' WHERE id = $1::uuid`, hv.OrderID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE seat_holds SET consumed_at = now() WHERE id = $1::uuid`, hv.HoldID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CancelHold(ctx, hv.HoldID, fix.IdentityID); !errors.Is(err, domain.ErrHoldNotCancellable) {
		t.Errorf("consumed: %v, muon ErrHoldNotCancellable", err)
	}
}

func TestCancelHold_HoldDaHetHanKhongTraKhoLanNua(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	const bucket = 9
	hv, _ := holdFor(t, repo, fix, bucket, 4)

	if ok, err := repo.ReleaseHold(ctx, hv.HoldID); err != nil || !ok {
		t.Fatalf("ReleaseHold: %v %v", ok, err)
	}
	res, err := repo.CancelHold(ctx, hv.HoldID, fix.IdentityID)
	if err != nil || res.Cancelled {
		t.Fatalf("huy hold da het han = %+v, %v; muon (false, nil)", res, err)
	}
	if got := availableOf(t, pool, fix, bucket); got != 10 {
		t.Errorf("available = %d, muon 10 (khong cong hai lan)", got)
	}
}

func TestListTiers(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)

	// Them hang ve re hon: ORDER BY price_cents truoc.
	if _, err := pool.Exec(ctx, `INSERT INTO ticket_types (event_id, name, price_cents, quota, bucket_count)
		VALUES ($1::uuid, 'GA', 100000, 50, 4)`, fix.EventID); err != nil {
		t.Fatal(err)
	}
	tiers, err := repo.ListTiers(ctx, fix.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if len(tiers) != 2 || tiers[0].Name != "GA" || tiers[0].Capacity != 50 ||
		tiers[1].Name != "VIP" || tiers[1].Capacity != 320 || tiers[1].TicketTypeID != fix.TicketTypeID {
		t.Errorf("tiers = %+v", tiers)
	}

	if _, err := repo.ListTiers(ctx, "not-uuid"); !errors.Is(err, domain.ErrEventNotFound) {
		t.Errorf("id sai: %v", err)
	}
	if _, err := repo.ListTiers(ctx, uuid.NewString()); !errors.Is(err, domain.ErrEventNotFound) {
		t.Errorf("su kien la: %v", err)
	}
	// Su kien DRAFT khong duoc ban.
	if _, err := pool.Exec(ctx, `UPDATE events SET status = 'DRAFT' WHERE id = $1::uuid`, fix.EventID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ListTiers(ctx, fix.EventID); !errors.Is(err, domain.ErrEventNotFound) {
		t.Errorf("su kien DRAFT: %v", err)
	}
}

func TestGetActiveHold(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)

	if _, err := repo.GetActiveHold(ctx, fix.EventID, fix.IdentityID); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("chua co hold: %v", err)
	}
	hv, _ := holdFor(t, repo, fix, 11, 2)
	got, err := repo.GetActiveHold(ctx, fix.EventID, fix.IdentityID)
	if err != nil {
		t.Fatal(err)
	}
	if got.OrderID != hv.OrderID || got.HoldID != hv.HoldID || got.Bucket != 11 || got.ExpiresAt.IsZero() {
		t.Errorf("hold = %+v, muon %+v", got, hv)
	}
	// Hold da tra thi khong con la hold dang song.
	if _, err := repo.ReleaseHold(ctx, hv.HoldID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetActiveHold(ctx, fix.EventID, fix.IdentityID); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("sau release: %v", err)
	}
}

func TestHoldStates(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	live, liveHex := holdFor(t, repo, fix, 1, 1)

	// Hai hold khac (khac nguoi mua) de co released va consumed.
	mk := func(bucket int) (port.HoldView, string) {
		buyer := uuid.NewString()
		if _, err := pool.Exec(ctx, `INSERT INTO identities (id, email, password_hash, role, otp_verified_at)
			VALUES ($1::uuid, $2, 'h', 'buyer', now())`, buyer, buyer+"@t.com"); err != nil {
			t.Fatal(err)
		}
		id := domain.NewID()
		out, err := repo.PersistHold(ctx, port.PersistHoldParams{
			EventID: fix.EventID, TicketTypeID: fix.TicketTypeID, IdentityID: buyer, HoldID: id,
			Bucket: bucket, Quantity: 1, UnitCents: 1, ExpiresAt: time.Now().Add(time.Minute), MaxPerIdentity: 4,
		})
		if err != nil {
			t.Fatal(err)
		}
		return out, id
	}
	rel, relHex := mk(2)
	con, conHex := mk(3)
	if ok, err := repo.ReleaseHold(ctx, rel.HoldID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE seat_holds SET consumed_at = now() WHERE id = $1::uuid`, con.HoldID); err != nil {
		t.Fatal(err)
	}

	unknown := domain.NewID()
	got, err := repo.HoldStates(ctx, []string{liveHex, relHex, conHex, unknown, "not-a-uuid"})
	if err != nil {
		t.Fatal(err)
	}
	if st, ok := got[liveHex]; !ok || st.Released || st.Consumed {
		t.Errorf("hold song = %+v, %v", st, ok)
	}
	if st := got[relHex]; !st.Released || st.Consumed {
		t.Errorf("hold da tra = %+v", st)
	}
	if st := got[conHex]; st.Released || !st.Consumed {
		t.Errorf("hold da dung = %+v", st)
	}
	if _, ok := got[unknown]; ok {
		t.Error("hold chua ghi Postgres khong duoc co trong ket qua")
	}
	if _, ok := got["not-a-uuid"]; ok {
		t.Error("id sai dinh dang khong duoc co trong ket qua")
	}
	_ = live

	if empty, err := repo.HoldStates(ctx, nil); err != nil || len(empty) != 0 {
		t.Errorf("rong: %v %v", empty, err)
	}
}

func TestGetPurchaseLimit_IdSaiVaSuKienKhongBan(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)

	if _, err := repo.GetPurchaseLimit(ctx, "bad", fix.IdentityID); !errors.Is(err, domain.ErrEventNotFound) {
		t.Errorf("event id sai: %v", err)
	}
	if _, err := repo.GetPurchaseLimit(ctx, fix.EventID, "bad"); !errors.Is(err, domain.ErrEventNotFound) {
		t.Errorf("identity sai: %v", err)
	}
	if _, err := repo.GetPurchaseLimit(ctx, uuid.NewString(), fix.IdentityID); !errors.Is(err, domain.ErrEventNotFound) {
		t.Errorf("su kien la: %v", err)
	}
	l, err := repo.GetPurchaseLimit(ctx, fix.EventID, fix.IdentityID)
	if err != nil || l.MaxPerIdentity != 4 || l.MaxPerOrder != 4 || l.Used != 0 || l.HasActiveHold {
		t.Errorf("han muc = %+v, %v", l, err)
	}
	holdFor(t, repo, fix, 1, 2)
	l, err = repo.GetPurchaseLimit(ctx, fix.EventID, fix.IdentityID)
	if err != nil || !l.HasActiveHold || l.Used != 2 {
		t.Errorf("sau hold: %+v, %v", l, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE events SET status = 'CLOSED' WHERE id = $1::uuid`, fix.EventID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetPurchaseLimit(ctx, fix.EventID, fix.IdentityID); !errors.Is(err, domain.ErrEventNotFound) {
		t.Errorf("su kien CLOSED: %v", err)
	}
}

func TestInitInventory_LoiNghiepVu(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	if err := repo.InitInventory(ctx, fix.TicketTypeID, -1, 4); !errors.Is(err, domain.ErrNegativeQuota) {
		t.Errorf("quota am: %v, muon ErrNegativeQuota", err)
	}
	if err := repo.InitInventory(ctx, uuid.NewString(), 10, 2); err == nil {
		t.Error("ticket_type khong ton tai phai vi pham FK")
	}
}

func TestPersistHold_ThieuMaxPerIdentityVaVuotHanMuc(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	p := port.PersistHoldParams{
		EventID: fix.EventID, TicketTypeID: fix.TicketTypeID, IdentityID: fix.IdentityID,
		HoldID: domain.NewID(), Bucket: 0, Quantity: 1, UnitCents: 1,
		ExpiresAt: time.Now().Add(time.Minute), MaxPerIdentity: 0,
	}
	if _, err := repo.PersistHold(ctx, p); err == nil {
		t.Error("MaxPerIdentity=0 phai bi tu choi (khong mo duong vuot BR-O4)")
	}
	p.MaxPerIdentity, p.Quantity = 4, 5
	if _, err := repo.PersistHold(ctx, p); !errors.Is(err, domain.ErrPerIdentityLimit) {
		t.Errorf("vuot han muc: %v", err)
	}
	if got := availableOf(t, pool, fix, 0); got != 10 {
		t.Errorf("tu choi khong duoc tru kho: %d", got)
	}
}

// Phat ve tu don PAID: ve + hold consumed + outbox trong mot transaction, goi lai la idempotent.
func TestTicketRepository_PhatVeVaDoc(t *testing.T) {
	repo, pool := setupPostgresTest(t)
	ctx := context.Background()
	fix := seedTestEvent(t, pool, 320)
	hv, _ := holdFor(t, repo, fix, 5, 2)

	// Chua thanh toan: khong phat ve.
	info, err := repo.GetOrderForIssuance(ctx, hv.OrderID)
	if err != nil {
		t.Fatalf("GetOrderForIssuance: %v", err)
	}
	if info.OrderID != hv.OrderID || info.EventID != fix.EventID || info.IdentityID != fix.IdentityID ||
		info.Status != "HELD" || len(info.Items) != 1 || info.Items[0].Quantity != 2 ||
		info.Items[0].TicketTypeID != fix.TicketTypeID || info.Items[0].UnitCents != 500000 {
		t.Fatalf("info = %+v", info)
	}
	mkTickets := func() []domain.Ticket {
		out := make([]domain.Ticket, 2)
		for i := range out {
			out[i] = domain.Ticket{
				ID: uuid.NewString(), OrderID: hv.OrderID, TicketTypeID: fix.TicketTypeID,
				JTI: "jti-" + uuid.NewString(), QRSig: "sig", Status: domain.TicketStatusIssued,
				CreatedAt: time.Now().UTC().Add(time.Duration(i) * time.Millisecond),
			}
		}
		return out
	}
	if _, err := repo.IssueTicketsTx(ctx, info, mkTickets(), "trace-0"); !errors.Is(err, domain.ErrOrderNotPaid) {
		t.Fatalf("don HELD: %v, muon ErrOrderNotPaid", err)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM tickets WHERE order_id = $1::uuid`, hv.OrderID).Scan(&n)
	if n != 0 {
		t.Fatalf("ve bi ghi du don chua tra tien: %d", n)
	}

	// PAID -> phat ve: ISSUED, hold consumed, outbox ghi dung mot lan.
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'PAID' WHERE id = $1::uuid`, hv.OrderID); err != nil {
		t.Fatal(err)
	}
	tickets := mkTickets()
	already, err := repo.IssueTicketsTx(ctx, info, tickets, "trace-1")
	if err != nil || already {
		t.Fatalf("IssueTicketsTx = %v, %v", already, err)
	}
	var status string
	var consumed *time.Time
	_ = pool.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1::uuid`, hv.OrderID).Scan(&status)
	_ = pool.QueryRow(ctx, `SELECT consumed_at FROM seat_holds WHERE id = $1::uuid`, hv.HoldID).Scan(&consumed)
	if status != "ISSUED" || consumed == nil {
		t.Errorf("don = %s, consumed_at = %v", status, consumed)
	}
	if c := countOutbox(t, pool, hv.OrderID, "ticketing.ticket.issued"); c != 1 {
		t.Errorf("outbox ticket.issued = %d, muon 1", c)
	}
	var trace string
	var payload []byte
	_ = pool.QueryRow(ctx, `SELECT trace_id, payload FROM outbox_events WHERE routing_key = 'ticketing.ticket.issued'
		AND aggregate_id = $1::uuid`, hv.OrderID).Scan(&trace, &payload)
	if trace != "trace-1" || !strings.Contains(string(payload), `"ticket_count": 2`) {
		t.Errorf("outbox trace=%q payload=%s", trace, payload)
	}

	// Goi lai (AC-3 idempotent): alreadyIssued, khong them ve hay outbox.
	again, err := repo.IssueTicketsTx(ctx, info, mkTickets(), "trace-2")
	if err != nil || !again {
		t.Fatalf("goi lai = %v, %v; muon alreadyIssued", again, err)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM tickets WHERE order_id = $1::uuid`, hv.OrderID).Scan(&n)
	if n != 2 {
		t.Errorf("so ve = %d, muon 2", n)
	}
	if c := countOutbox(t, pool, hv.OrderID, "ticketing.ticket.issued"); c != 1 {
		t.Errorf("outbox bi ghi lai: %d", c)
	}

	// Doc ve theo don va theo JTI.
	got, err := repo.GetTicketsByOrderID(ctx, hv.OrderID)
	if err != nil || len(got) != 2 {
		t.Fatalf("GetTicketsByOrderID = %d, %v", len(got), err)
	}
	if got[0].ID != tickets[0].ID || got[1].ID != tickets[1].ID || got[0].Status != domain.TicketStatusIssued ||
		got[0].QRSig != "sig" || got[0].CheckedInAt != nil {
		t.Errorf("ve = %+v", got)
	}
	byJTI, err := repo.GetTicketByJTI(ctx, tickets[1].JTI)
	if err != nil || byJTI.ID != tickets[1].ID || byJTI.OrderID != hv.OrderID {
		t.Errorf("GetTicketByJTI = %+v, %v", byJTI, err)
	}
	if _, err := repo.GetTicketByJTI(ctx, "jti-khong-co"); !errors.Is(err, domain.ErrTicketNotFound) {
		t.Errorf("jti la: %v", err)
	}
	if none, err := repo.GetTicketsByOrderID(ctx, "bad"); err != nil || none != nil {
		t.Errorf("id sai: %v %v", none, err)
	}
	if none, err := repo.GetTicketsByOrderID(ctx, uuid.NewString()); err != nil || len(none) != 0 {
		t.Errorf("don khong ve: %v %v", none, err)
	}
}

func TestTicketRepository_LoiDauVao(t *testing.T) {
	repo, _ := setupPostgresTest(t)
	ctx := context.Background()
	if _, err := repo.GetOrderForIssuance(ctx, "bad"); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("id sai: %v", err)
	}
	if _, err := repo.GetOrderForIssuance(ctx, uuid.NewString()); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("don la: %v", err)
	}
	if _, err := repo.IssueTicketsTx(ctx, port.OrderIssuanceInfo{OrderID: "bad"}, nil, ""); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("IssueTicketsTx id sai: %v", err)
	}
	if _, err := repo.IssueTicketsTx(ctx, port.OrderIssuanceInfo{OrderID: uuid.NewString()}, nil, ""); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("IssueTicketsTx don la: %v", err)
	}
	if err := repo.UpdateTicketStatus(ctx, "bad", domain.TicketStatusIssued, domain.TicketStatusCheckedIn, nil); !errors.Is(err, domain.ErrTicketNotFound) {
		t.Errorf("UpdateTicketStatus id sai: %v", err)
	}
	if ids, err := repo.ListOrderHoldIDs(ctx, "bad"); err != nil || ids != nil {
		t.Errorf("ListOrderHoldIDs id sai: %v %v", ids, err)
	}
}
