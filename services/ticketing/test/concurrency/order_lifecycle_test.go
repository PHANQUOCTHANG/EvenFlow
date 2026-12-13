//go:build integration

package concurrency

// EV-133 / EV-135 -- vong doi don hang tren Postgres + Redis THAT, qua chinh cac use case production:
// giu ghe 10 phut (BR-O2), bam mua lai nhan dung hold cu (BR-O3), Idempotency-Key tren HTTP (BR-O5),
// het han tra kho dung mot lan (BR-O7), phat ve QR ky HMAC va check-in dung mot lan (BR-O8).
//
// Bang test case tuong ung: docs/kiem-thu/test-cases-order-lifecycle.md (TC-OL-xx).

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/authx"
	"github.com/eventflow/eventflow/libs/go/idem"
	httpadapter "github.com/eventflow/eventflow/services/ticketing/internal/adapter/http"
	"github.com/eventflow/eventflow/services/ticketing/internal/app"
	"github.com/eventflow/eventflow/services/ticketing/internal/domain"
	"github.com/eventflow/eventflow/services/ticketing/internal/port"
)

// qrSecret chi dung cho test; production doc HMAC_QR_SECRET.
var qrSecret = []byte("order-lifecycle-test-secret-32-bytes!")

// lifecycle gom cac use case phat ve / check-in, noi day du nhu cmd/server/main.go.
type lifecycle struct {
	issue   *app.IssueTicketsUseCase
	checkIn *app.CheckInTicketUseCase
}

// newLifecycle dung use case voi dong ho cua cong soat ve la gateClock (nil = gio that).
func (e *TestEnv) newLifecycle(t *testing.T, gateClock func() time.Time) lifecycle {
	t.Helper()
	issuer, err := authx.NewQREngine(qrSecret)
	if err != nil {
		t.Fatal(err)
	}
	scanner, err := authx.NewQREngine(qrSecret)
	if err != nil {
		t.Fatal(err)
	}
	verify := app.NewVerifyTicketUseCase(e.repo, scanner, e.Logger)
	checkIn := app.NewCheckInTicketUseCase(verify, e.repo, e.Logger)
	if gateClock != nil {
		scanner.WithClock(gateClock)
		verify.WithClock(gateClock)
		checkIn.WithClock(gateClock)
	}
	return lifecycle{
		issue:   app.NewIssueTicketsUseCase(e.repo, issuer, e.Logger).WithHoldCleanup(e.repo, e.gate),
		checkIn: checkIn,
	}
}

// pay mo phong service payment bang dung hai cau UPDATE cua no: HELD -> PAYMENT_PENDING -> PAID.
func (e *TestEnv) pay(t *testing.T, orderID string) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`UPDATE orders SET status = 'PAYMENT_PENDING', updated_at = now() WHERE id = $1::uuid AND status = 'HELD'`,
		`UPDATE orders SET status = 'PAID', updated_at = now() WHERE id = $1::uuid AND status IN ('HELD', 'PAYMENT_PENDING')`,
	} {
		tag, err := e.pool.Exec(ctx, q, orderID)
		if err != nil {
			t.Fatal(err)
		}
		if tag.RowsAffected() != 1 {
			t.Fatalf("thanh toan: %q khong doi dong nao", q)
		}
	}
}

func (e *TestEnv) orderStatus(t *testing.T, orderID string) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), `SELECT status FROM orders WHERE id = $1::uuid`, orderID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// paidAndIssued giu qty ve cho khach n, thanh toan roi phat ve.
func (e *TestEnv) paidAndIssued(t *testing.T, lc lifecycle, eventID, ticketTypeID string, n, qty int) port.IssueTicketsResult {
	t.Helper()
	_, hold := e.holdFor(t, eventID, ticketTypeID, n, qty)
	e.pay(t, hold.OrderID)
	res, err := lc.issue.Execute(context.Background(), port.IssueTicketsParams{OrderID: hold.OrderID})
	if err != nil {
		t.Fatalf("phat ve: %v", err)
	}
	return res
}

// TC-OL-01 (BR-O2): hold co han dung 10:00 tinh tu luc giu thanh cong, va Postgres luu dung moc do.
func TestVongDoiDon_GiuGheDung10Phut(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)

	before := time.Now()
	_, hold := env.holdFor(t, eventID, ticketTypeID, 9501, 2)
	after := time.Now()

	if hold.ExpiresAt.Before(before.Add(10*time.Minute)) || hold.ExpiresAt.After(after.Add(10*time.Minute)) {
		t.Fatalf("expires_at = %v, muon trong [%v, %v]", hold.ExpiresAt, before.Add(10*time.Minute), after.Add(10*time.Minute))
	}
	// Postgres luu microgiay; so voi expires_at tra cho client sau khi lam tron cung muc.
	var orderExp, holdExp time.Time
	if err := env.pool.QueryRow(context.Background(), `
		SELECT o.expires_at, h.expires_at FROM orders o JOIN seat_holds h ON h.order_id = o.id
		 WHERE o.id = $1::uuid`, hold.OrderID).Scan(&orderExp, &holdExp); err != nil {
		t.Fatal(err)
	}
	want := hold.ExpiresAt.Truncate(time.Microsecond)
	if !orderExp.Equal(want) || !holdExp.Equal(want) {
		t.Fatalf("Postgres luu orders=%v seat_holds=%v, client nhan %v", orderExp, holdExp, want)
	}
}

// TC-OL-02 (BR-O3): bam mua lai -- ke ca doi so luong -- nhan dung hold cu, dong ho khong reset,
// khong tru them kho, khong tao don thu hai.
func TestVongDoiDon_BamMuaLaiNhanDungHoldCu(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)
	owner, first := env.holdFor(t, eventID, ticketTypeID, 9502, 2)

	time.Sleep(50 * time.Millisecond) // neu dong ho bi reset thi expires_at se doi thay
	for _, qty := range []int{2, 1, 4} {
		_, again := env.holdFor(t, eventID, ticketTypeID, 9502, qty)
		if again.OrderID != first.OrderID || again.HoldID != first.HoldID {
			t.Fatalf("qty=%d: nhan hold %s/%s, muon hold cu %s/%s", qty, again.OrderID, again.HoldID, first.OrderID, first.HoldID)
		}
		if !again.ExpiresAt.Equal(first.ExpiresAt.Truncate(time.Microsecond)) {
			t.Fatalf("qty=%d: expires_at doi tu %v thanh %v -- dong ho bi reset", qty, first.ExpiresAt, again.ExpiresAt)
		}
	}
	if got := env.TotalAvailable(t, ticketTypeID); got != quota-2 {
		t.Fatalf("ton kho = %d, muon %d (chi tru 2 ve cua hold dau)", got, quota-2)
	}
	if n := env.queryInt(t, `SELECT count(*)::int FROM orders WHERE event_id = $1::uuid AND identity_id = $2::uuid`,
		eventID, owner); n != 1 {
		t.Fatalf("so don cua khach = %d, muon 1", n)
	}
}

// TC-OL-03 (BR-O2, BR-O7): het han -> sweeper tra kho dung mot lan, don EXPIRED; khach giu lai duoc
// voi don moi.
func TestVongDoiDon_HetHanTraKhoMotLanRoiGiuLaiDuoc(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)
	env.SetHoldTTL(t, eventID, time.Second)
	_, hold := env.holdFor(t, eventID, ticketTypeID, 9503, 3)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { env.RunSweeper(ctx, eventID); close(done) }()
	deadline := time.Now().Add(10 * time.Second)
	for env.orderStatus(t, hold.OrderID) != "EXPIRED" {
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("don van %s sau 10 giay", env.orderStatus(t, hold.OrderID))
		}
		time.Sleep(100 * time.Millisecond)
	}
	// De sweeper quet them vai chu ky tren hold da tra: kho khong duoc phong len.
	time.Sleep(5 * sweeperInterval)
	cancel()
	<-done

	if got := env.TotalAvailable(t, ticketTypeID); got != quota {
		t.Fatalf("ton kho Postgres = %d, muon %d", got, quota)
	}
	if d := env.InventoryDrift(t, eventID, ticketTypeID); d != 0 {
		t.Fatalf("Redis lech Postgres %d ve", d)
	}
	if n := env.queryInt(t, `SELECT count(*)::int FROM seat_holds WHERE order_id = $1::uuid AND released_at IS NOT NULL`,
		hold.OrderID); n != 1 {
		t.Fatalf("hold da tra = %d, muon 1", n)
	}

	env.SetHoldTTL(t, eventID, 10*time.Minute)
	_, again := env.holdFor(t, eventID, ticketTypeID, 9503, 3)
	if again.OrderID == hold.OrderID {
		t.Fatal("giu lai sau khi het han phai la don moi")
	}
	if got := env.TotalAvailable(t, ticketTypeID); got != quota-3 {
		t.Fatalf("ton kho sau khi giu lai = %d, muon %d", got, quota-3)
	}
}

// TC-OL-04 (EV-133 AC-1): don chua thanh toan khong duoc phat ve.
func TestVongDoiDon_ChuaThanhToanKhongPhatVe(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)
	lc := env.newLifecycle(t, nil)
	_, hold := env.holdFor(t, eventID, ticketTypeID, 9504, 2)

	if _, err := lc.issue.Execute(context.Background(), port.IssueTicketsParams{OrderID: hold.OrderID}); !errors.Is(err, domain.ErrOrderNotPaid) {
		t.Fatalf("phat ve cho don HELD: muon ErrOrderNotPaid, nhan %v", err)
	}
	if n := env.queryInt(t, `SELECT count(*)::int FROM tickets WHERE order_id = $1::uuid`, hold.OrderID); n != 0 {
		t.Fatalf("co %d ve cho don chua thanh toan", n)
	}
	if s := env.orderStatus(t, hold.OrderID); s != "HELD" {
		t.Fatalf("trang thai don = %s, muon HELD", s)
	}
}

// TC-OL-05 (BR-O1, BR-O7, BR-O8): thanh toan xong -> du so ve, jti khong trung, don ISSUED, hold
// consumed (sweeper khong tra kho cua ve da ban), Redis da don hold, dung mot outbox ticket.issued.
func TestVongDoiDon_ThanhToanXongPhatDuVeVaGiuKho(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)
	env.SetHoldTTL(t, eventID, time.Second)
	lc := env.newLifecycle(t, nil)
	res := env.paidAndIssued(t, lc, eventID, ticketTypeID, 9505, 3)

	if len(res.Tickets) != 3 || res.AlreadyIssued {
		t.Fatalf("ket qua phat ve = %d ve, already=%v", len(res.Tickets), res.AlreadyIssued)
	}
	jtis := map[string]bool{}
	for _, tk := range res.Tickets {
		if tk.Status != domain.TicketStatusIssued || tk.QRPayload == "" || jtis[tk.JTI] {
			t.Fatalf("ve khong hop le hoac trung jti: %+v", tk.Ticket)
		}
		jtis[tk.JTI] = true
	}
	if s := env.orderStatus(t, res.OrderID); s != "ISSUED" {
		t.Fatalf("trang thai don = %s, muon ISSUED", s)
	}
	if n := env.queryInt(t, `SELECT count(*)::int FROM seat_holds WHERE order_id = $1::uuid AND consumed_at IS NOT NULL AND released_at IS NULL`,
		res.OrderID); n != 1 {
		t.Fatalf("hold consumed = %d, muon 1", n)
	}
	if n := env.redisHolds(t, eventID); n != 0 {
		t.Fatalf("Redis con %d hold sau khi phat ve", n)
	}

	// Hold TTL 1 giay da qua: sweeper chay van khong duoc tra 3 ve da ban.
	time.Sleep(1200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 10*sweeperInterval)
	env.RunSweeper(ctx, eventID)
	cancel()
	if got := env.TotalAvailable(t, ticketTypeID); got != quota-3 {
		t.Fatalf("ton kho sau sweeper = %d, muon %d -- ve da ban bi tra lai kho", got, quota-3)
	}
	if n := env.queryInt(t, `SELECT count(*)::int FROM outbox_events WHERE aggregate_id = $1 AND routing_key = 'ticketing.ticket.issued'`,
		res.OrderID); n != 1 {
		t.Fatalf("outbox ticket.issued = %d, muon 1", n)
	}
}

// TC-OL-06 (EV-133 AC-3): phat ve lap lai -- tuan tu va 20 goroutine dong thoi (consumer order.paid
// nhan trung + client goi lai) -- khong tao ve trung; moi lan tra cung mot bo ve.
func TestVongDoiDon_PhatVeLapLaiKhongTrung(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)
	lc := env.newLifecycle(t, nil)
	_, hold := env.holdFor(t, eventID, ticketTypeID, 9506, 2)
	env.pay(t, hold.OrderID)

	const callers = 20
	var wg sync.WaitGroup
	results := make([]port.IssueTicketsResult, callers)
	errs := make([]error, callers)
	start := make(chan struct{})
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i], errs[i] = lc.issue.Execute(context.Background(), port.IssueTicketsParams{OrderID: hold.OrderID})
		}()
	}
	close(start)
	wg.Wait()

	if n := env.queryInt(t, `SELECT count(*)::int FROM tickets WHERE order_id = $1::uuid`, hold.OrderID); n != 2 {
		t.Fatalf("co %d ve trong DB, muon 2", n)
	}
	want := ticketIDs(results[0])
	for i := range callers {
		if errs[i] != nil {
			t.Fatalf("goi %d: %v", i, errs[i])
		}
		if got := ticketIDs(results[i]); got != want {
			t.Fatalf("goi %d tra bo ve %s, muon %s", i, got, want)
		}
	}
	again, err := lc.issue.Execute(context.Background(), port.IssueTicketsParams{OrderID: hold.OrderID})
	if err != nil || !again.AlreadyIssued || ticketIDs(again) != want {
		t.Fatalf("goi lai tuan tu: already=%v ve=%s err=%v", again.AlreadyIssued, ticketIDs(again), err)
	}
	if n := env.queryInt(t, `SELECT count(*)::int FROM outbox_events WHERE aggregate_id = $1 AND routing_key = 'ticketing.ticket.issued'`,
		hold.OrderID); n != 1 {
		t.Fatalf("outbox ticket.issued = %d, muon 1", n)
	}
}

func ticketIDs(r port.IssueTicketsResult) string {
	ids := make([]string, len(r.Tickets))
	for i, tk := range r.Tickets {
		ids[i] = tk.ID
	}
	// GetTicketsByOrderID sap theo created_at; ve cung luc phat nen so sanh khong phu thuoc thu tu.
	slices.Sort(ids)
	return strings.Join(ids, ",")
}

// TC-OL-07 (BR-O8): check-in doi ISSUED -> CHECKED_IN dung mot lan; quet lai bi tu choi; 20 may quet
// cung mot ve cung luc thi chi mot may cho vao.
func TestVongDoiDon_CheckInDungMotLan(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)
	lc := env.newLifecycle(t, nil)
	res := env.paidAndIssued(t, lc, eventID, ticketTypeID, 9507, 2)
	ctx := context.Background()

	first := res.Tickets[0]
	out, err := lc.checkIn.Execute(ctx, port.VerifyTicketParams{QRPayload: first.QRPayload})
	if err != nil || !out.Valid || out.Ticket.Status != domain.TicketStatusCheckedIn {
		t.Fatalf("check-in lan dau: valid=%v status=%s err=%v", out.Valid, out.Ticket.Status, err)
	}
	var status string
	var at *time.Time
	if err := env.pool.QueryRow(ctx, `SELECT status, checked_in_at FROM tickets WHERE id = $1::uuid`, first.ID).Scan(&status, &at); err != nil {
		t.Fatal(err)
	}
	if status != "CHECKED_IN" || at == nil {
		t.Fatalf("DB: status=%s checked_in_at=%v", status, at)
	}
	if _, err := lc.checkIn.Execute(ctx, port.VerifyTicketParams{QRPayload: first.QRPayload}); !errors.Is(err, domain.ErrTicketAlreadyUsed) {
		t.Fatalf("quet lai: muon ErrTicketAlreadyUsed, nhan %v", err)
	}

	// Dua that giua cac may quet: moi may verify xong (deu thay ISSUED) roi moi duoc UPDATE. Khong co
	// barrier thi goroutine thuong chay noi duoi nhau, buoc verify da chan het, va test khong con do
	// UPDATE co dieu kien -- da thu: bo "AND status = $4" ma test cu van xanh.
	second := res.Tickets[1]
	const scanners = 20
	var verified sync.WaitGroup
	verified.Add(scanners)
	racing := app.NewCheckInTicketUseCase(barrierVerifier{
		inner: app.NewVerifyTicketUseCase(env.repo, mustEngine(t), env.Logger), wg: &verified,
	}, env.repo, env.Logger)
	var ok, used atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range scanners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := racing.Execute(ctx, port.VerifyTicketParams{QRPayload: second.QRPayload})
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, domain.ErrTicketAlreadyUsed):
				used.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if ok.Load() != 1 || used.Load() != scanners-1 {
		t.Fatalf("%d may quet: %d cho vao, %d bao da dung; muon 1 va %d", scanners, ok.Load(), used.Load(), scanners-1)
	}
}

// barrierVerifier giu moi lan verify lai cho toi khi du wg lan verify cung xong.
type barrierVerifier struct {
	inner app.TicketVerifier
	wg    *sync.WaitGroup
}

func (b barrierVerifier) Execute(ctx context.Context, in port.VerifyTicketParams) (port.VerifyTicketResult, error) {
	res, err := b.inner.Execute(ctx, in)
	b.wg.Done()
	b.wg.Wait()
	return res, err
}

// TC-OL-08 (BR-O8): QR bi sua noi dung, ky bang secret khac, hoac jti khong co trong he thong
// deu bi tu choi va khong doi trang thai ve nao.
func TestVongDoiDon_QRGiaMaoBiTuChoi(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)
	lc := env.newLifecycle(t, nil)
	res := env.paidAndIssued(t, lc, eventID, ticketTypeID, 9508, 1)
	tk := res.Tickets[0]
	ctx := context.Background()

	// Sua payload: doi ticket_type trong claims roi giu chu ky cu.
	parts := strings.SplitN(tk.QRPayload, ".", 2)
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	edited := bytes.Replace(raw, []byte(ticketTypeID), []byte("11111111-2222-4333-8444-555555555555"), 1)
	tampered := base64.RawURLEncoding.EncodeToString(edited) + "." + parts[1]

	other, _ := authx.NewQREngine([]byte("mot-secret-khac-cua-ke-gia-mao-32b!"))
	forged, _, err := other.Sign(authx.TicketClaims{TicketID: tk.ID, OrderID: tk.OrderID, EventID: eventID,
		TicketTypeID: ticketTypeID, JTI: tk.JTI, IssuedAt: time.Now().Unix()})
	if err != nil {
		t.Fatal(err)
	}
	right, _ := authx.NewQREngine(qrSecret)
	unknown, _, err := right.Sign(authx.TicketClaims{TicketID: tk.ID, OrderID: tk.OrderID, EventID: eventID,
		TicketTypeID: ticketTypeID, JTI: "jti-khong-ton-tai", IssuedAt: time.Now().Unix()})
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct {
		qr   string
		want error
	}{
		"sua noi dung":        {tampered, domain.ErrTamperedQR},
		"ky bang secret khac": {forged, domain.ErrTamperedQR},
		"jti khong ton tai":   {unknown, domain.ErrTicketNotFound},
	} {
		if _, err := lc.checkIn.Execute(ctx, port.VerifyTicketParams{QRPayload: c.qr}); !errors.Is(err, c.want) {
			t.Errorf("%s: muon %v, nhan %v", name, c.want, err)
		}
	}
	if n := env.queryInt(t, `SELECT count(*)::int FROM tickets WHERE order_id = $1::uuid AND status = 'ISSUED'`, tk.OrderID); n != 1 {
		t.Fatalf("ve that phai con ISSUED sau cac lan quet gia")
	}
}

// TC-OL-09 (BR-O8): ve phat hanh phai vao cua duoc vao ngay su kien.
//
// Su kien test bat dau sau 30 ngay (SeedEvent). Cong soat ve quet QR 11 phut sau khi phat ve -- van
// truoc gio su kien rat xa -- thi ve phai hop le. QR duoc ky voi exp = orders.expires_at, ma cot do
// la han HOLD (BR-O2, now + 10 phut) va khong service nao cap nhat lai khi don thanh PAID/ISSUED.
func TestVongDoiDon_VeConHieuLucDenNgaySuKien(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)
	lc := env.newLifecycle(t, nil)
	res := env.paidAndIssued(t, lc, eventID, ticketTypeID, 9509, 1)
	tk := res.Tickets[0]

	var startsAt time.Time
	if err := env.pool.QueryRow(context.Background(), `SELECT starts_at FROM events WHERE id = $1::uuid`, eventID).Scan(&startsAt); err != nil {
		t.Fatal(err)
	}
	claims, err := mustEngine(t).Verify(tk.QRPayload)
	if err != nil {
		t.Fatalf("QR vua phat: %v", err)
	}
	if claims.ExpiresAt != 0 && claims.ExpiresAt < startsAt.Unix() {
		t.Errorf("QR het han luc %v, truoc gio su kien %v", time.Unix(claims.ExpiresAt, 0), startsAt)
	}

	gate := env.newLifecycle(t, func() time.Time { return time.Now().Add(11 * time.Minute) })
	out, err := gate.checkIn.Execute(context.Background(), port.VerifyTicketParams{QRPayload: tk.QRPayload})
	if err != nil || !out.Valid {
		t.Fatalf("check-in 11 phut sau khi phat ve (su kien con 30 ngay): valid=%v msg=%q err=%v", out.Valid, out.Message, err)
	}
}

func mustEngine(t *testing.T) *authx.QREngine {
	t.Helper()
	e, err := authx.NewQREngine(qrSecret)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// TC-OL-10 (BR-O5): POST /holds qua HTTP voi middleware idem that (bang idempotency_keys). Cung key
// + cung body -> phat lai dung response cu, mot don; cung key + body khac -> 422; thieu key -> 400.
func TestVongDoiDon_IdempotencyKeyGiuGhe(t *testing.T) {
	env := setupEnv(t)
	eventID, ticketTypeID := env.SeedEvent(t, quota)
	queueSecret := []byte("queue-token-secret-for-tests-32b!")
	h := httpadapter.New(app.NewCreateHold(env.gate, env.repo, env.Logger), env.Logger).WithQueueTokens(queueSecret)
	mux := http.NewServeMux()
	h.Routes(mux, idem.Middleware(idem.NewPostgresStore(env.pool),
		idem.WithIdentity(func(r *http.Request) string { return r.Header.Get(authx.HeaderIdentityID) })))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	buyer := env.SeedIdentity(t, 9510)
	now := time.Now()
	token, err := authx.SignQueueToken(queueSecret, authx.QueueClaims{EventID: eventID, Subject: buyer,
		JTI: tokenOf(buyer), IssuedAt: now, ExpiresAt: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	post := func(key, body string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/events/"+eventID+"/holds", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(authx.HeaderIdentityID, buyer)
		req.Header.Set(authx.HeaderIdentityRole, "buyer")
		req.Header.Set("X-Queue-Token", token)
		if key != "" {
			req.Header.Set(idem.Header, key)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		return resp, buf.String()
	}

	body := `{"ticket_type_id":"` + ticketTypeID + `","quantity":2}`
	key := newUUID(t)
	r1, b1 := post(key, body)
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("lan 1: %d %s", r1.StatusCode, b1)
	}
	r2, b2 := post(key, body)
	if r2.StatusCode != http.StatusOK || b2 != b1 || r2.Header.Get(idem.ReplayedHeader) != "true" {
		t.Fatalf("phat lai: %d replayed=%q\n lan1=%s\n lan2=%s", r2.StatusCode, r2.Header.Get(idem.ReplayedHeader), b1, b2)
	}
	var view port.HoldView
	if err := json.Unmarshal([]byte(b1), &view); err != nil || view.OrderID == "" {
		t.Fatalf("body lan 1 khong phai HoldView: %s (%v)", b1, err)
	}

	if r, b := post(key, `{"ticket_type_id":"`+ticketTypeID+`","quantity":1}`); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("cung key, body khac: %d %s, muon 422", r.StatusCode, b)
	}
	if r, b := post("", body); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("thieu Idempotency-Key: %d %s, muon 400", r.StatusCode, b)
	}
	if n := env.queryInt(t, `SELECT count(*)::int FROM orders WHERE event_id = $1::uuid AND identity_id = $2::uuid`,
		eventID, buyer); n != 1 {
		t.Fatalf("so don = %d, muon 1", n)
	}
	if got := env.TotalAvailable(t, ticketTypeID); got != quota-2 {
		t.Fatalf("ton kho = %d, muon %d", got, quota-2)
	}
}
