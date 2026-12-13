//go:build integration

// Package paymentflow kiem luong thanh toan tren Postgres THAT, qua chinh cac use case va adapter cong
// thanh toan production: khoi tao (HELD -> PAYMENT_PENDING), webhook thanh cong / that bai, webhook lap
// lai exactly-once (BR-O6), webhook den truoc khi co don (payment_inbox + replay), va doi soat don treo
// qua 15 phut (huy + tra kho, BR-O7).
//
// Callback VNPay / MoMo duoc ky bang dung ham ky cua adapter voi secret test, voi bo truong ma cong
// that gui ve: ma giao dich cua cong (vnp_TransactionNo, transId) KHAC ma ta luu luc khoi tao.
//
// Bang test case tuong ung: docs/kiem-thu/test-cases-payment.md (TC-PM-xx).
package paymentflow

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventflow/eventflow/libs/go/testx"
	gw "github.com/eventflow/eventflow/services/payment/internal/adapter/gateway"
	"github.com/eventflow/eventflow/services/payment/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/payment/internal/app"
	"github.com/eventflow/eventflow/services/payment/internal/domain"
	"github.com/eventflow/eventflow/services/payment/internal/port"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testx.Shutdown()
	os.Exit(code)
}

const (
	vnpSecret  = "vnpay-hash-secret-for-tests"
	momoSecret = "momo-secret-key-for-tests"
	momoAccess = "momo-access-key"
	price      = 500_000 // VND / ve
)

type env struct {
	ctx      context.Context
	pool     *pgxpool.Pool
	repo     *postgres.Repository
	sandbox  *gw.SandboxGateway
	registry *gw.Registry
	log      *slog.Logger
}

func setup(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testx.Postgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	reg := gw.NewRegistry(domain.ProviderSandbox, []string{"sandbox", "vnpay", "momo"})
	sbx := gw.NewSandboxGateway(gw.SandboxModeSuccess)
	reg.Register(sbx)
	reg.Register(gw.NewVNPayGateway(gw.VNPayConfig{TmnCode: "EVFTEST", HashSecret: vnpSecret,
		BaseURL: "https://sandbox.vnpayment.vn/paymentv2/vpcpay.html", ReturnURL: "https://eventflow.test/return"}))
	reg.Register(gw.NewMoMoGateway(gw.MoMoConfig{PartnerCode: "MOMOTEST", AccessKey: momoAccess, SecretKey: momoSecret,
		ReturnURL: "https://eventflow.test/return", NotifyURL: "https://eventflow.test/ipn"}))

	return &env{ctx: ctx, pool: pool, repo: postgres.NewRepository(pool), sandbox: sbx, registry: reg,
		log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// order la mot don HELD qty ve, giu tren bucket 0 cua mot hang ve co 10 ve.
type order struct {
	ID, EventID, TicketTypeID string
	Qty                       int
}

func (e *env) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := e.pool.Exec(e.ctx, q, args...); err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
}

func (e *env) int(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, q, args...).Scan(&n); err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
	return n
}

func (e *env) str(t *testing.T, q string, args ...any) string {
	t.Helper()
	var s string
	if err := e.pool.QueryRow(e.ctx, q, args...).Scan(&s); err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
	return s
}

// seedEvent tao organizer, su kien ON_SALE va hang ve 10 ve tren 1 bucket.
func (e *env) seedEvent(t *testing.T) (eventID, ticketTypeID string) {
	t.Helper()
	org, eventID, ticketTypeID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	e.exec(t, `INSERT INTO identities (id, email, password_hash, role, otp_verified_at)
		VALUES ($1::uuid, $1::text || '@org.test', '!', 'organizer', now())`, org)
	e.exec(t, `INSERT INTO events (id, organizer_id, slug, title, starts_at, sale_start_at, status)
		VALUES ($1::uuid, $2, 'pm-' || $1::text, 'Payment flow', now() + interval '30 days', now(), 'ON_SALE')`, eventID, org)
	e.exec(t, `INSERT INTO ticket_types (id, event_id, name, price_cents, quota, bucket_count)
		VALUES ($1, $2, 'Standard', $3, 10, 1)`, ticketTypeID, eventID, price)
	e.exec(t, `INSERT INTO ticket_inventory (ticket_type_id, bucket, capacity, available) VALUES ($1, 0, 10, 10)`, ticketTypeID)
	return eventID, ticketTypeID
}

// seedHeldOrder giu qty ve cho mot khach moi, giong PersistHold cua ticketing: tru kho, tao don HELD,
// dong don va seat_hold.
func (e *env) seedHeldOrder(t *testing.T, eventID, ticketTypeID string, qty int) order {
	t.Helper()
	return e.seedHeldOrderID(t, uuid.NewString(), eventID, ticketTypeID, qty)
}

func (e *env) seedHeldOrderID(t *testing.T, id, eventID, ticketTypeID string, qty int) order {
	t.Helper()
	buyer := uuid.NewString()
	e.exec(t, `INSERT INTO identities (id, email, password_hash, role, otp_verified_at)
		VALUES ($1::uuid, $1::text || '@buyer.test', '!', 'buyer', now())`, buyer)
	e.exec(t, `UPDATE ticket_inventory SET available = available - $2 WHERE ticket_type_id = $1 AND bucket = 0`, ticketTypeID, qty)
	e.exec(t, `INSERT INTO orders (id, event_id, identity_id, status, total_cents, expires_at)
		VALUES ($1, $2, $3, 'HELD', $4, now() + interval '10 minutes')`, id, eventID, buyer, int64(price*qty))
	e.exec(t, `INSERT INTO order_items (order_id, ticket_type_id, bucket, quantity, unit_cents) VALUES ($1, $2, 0, $3, $4)`,
		id, ticketTypeID, qty, price)
	e.exec(t, `INSERT INTO seat_holds (order_id, ticket_type_id, bucket, quantity, expires_at)
		VALUES ($1, $2, 0, $3, now() + interval '10 minutes')`, id, ticketTypeID, qty)
	return order{ID: id, EventID: eventID, TicketTypeID: ticketTypeID, Qty: qty}
}

func (e *env) newOrder(t *testing.T, qty int) order {
	t.Helper()
	ev, tt := e.seedEvent(t)
	return e.seedHeldOrder(t, ev, tt, qty)
}

func (e *env) initiate(t *testing.T, o order, method domain.Provider) app.InitiatePaymentOutput {
	t.Helper()
	out, err := app.NewInitiatePaymentUseCase(e.repo, e.registry, port.SystemClock{}, uuidGen{}, e.log).
		Execute(e.ctx, app.InitiatePaymentInput{EventID: o.EventID, OrderID: o.ID, AmountCents: int64(price * o.Qty),
			Method: method, BuyerEmail: "buyer@eventflow.test", ReturnURL: "https://eventflow.test/return", ClientIP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("khoi tao thanh toan %s: %v", method, err)
	}
	return out
}

func (e *env) webhook(provider domain.Provider, params map[string]string) (domain.WebhookProcessResult, error) {
	return app.NewProcessWebhookUseCase(e.repo, e.registry, port.SystemClock{}, e.log).
		Execute(e.ctx, app.ProcessWebhookInput{Provider: provider, Params: params, TraceID: "test"})
}

func (e *env) status(t *testing.T, orderID string) string {
	t.Helper()
	return e.str(t, `SELECT status FROM orders WHERE id = $1`, orderID)
}

func (e *env) available(t *testing.T, ticketTypeID string) int {
	t.Helper()
	return e.int(t, `SELECT available FROM ticket_inventory WHERE ticket_type_id = $1 AND bucket = 0`, ticketTypeID)
}

func (e *env) outbox(t *testing.T, orderID, key string) int {
	t.Helper()
	return e.int(t, `SELECT count(*)::int FROM outbox_events WHERE aggregate_id = $1 AND routing_key = $2`, orderID, key)
}

type uuidGen struct{}

func (uuidGen) NewID() string { return uuid.NewString() }

// sandboxCallback la callback sandbox thanh cong, mang dung provider_txn_id cong da cap luc khoi tao.
func sandboxCallback(o order, pay app.InitiatePaymentOutput, status string) map[string]string {
	return map[string]string{"order_id": o.ID, "payment_id": pay.PaymentID, "provider_txn_id": pay.ProviderTxnID,
		"status": status, "timestamp": time.Now().UTC().Format(time.RFC3339)}
}

// vnpayIPN dung IPN VNPay nhu cong that gui: vnp_TxnRef la ma ta gui di (payment_id), vnp_OrderInfo
// lap lai nguyen van chuoi ta gui di, vnp_TransactionNo la ma giao dich do VNPay cap.
func vnpayIPN(t *testing.T, pay app.InitiatePaymentOutput, amount int64, vnpTxn string) map[string]string {
	t.Helper()
	u, err := url.Parse(pay.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	sent := u.Query()
	v := url.Values{}
	v.Set("vnp_TmnCode", sent.Get("vnp_TmnCode"))
	v.Set("vnp_Amount", strconv.FormatInt(amount*100, 10))
	v.Set("vnp_BankCode", "NCB")
	v.Set("vnp_OrderInfo", sent.Get("vnp_OrderInfo"))
	v.Set("vnp_PayDate", time.Now().In(time.FixedZone("ICT", 7*3600)).Format("20060102150405"))
	v.Set("vnp_ResponseCode", "00")
	v.Set("vnp_TransactionNo", vnpTxn)
	v.Set("vnp_TransactionStatus", "00")
	v.Set("vnp_TxnRef", sent.Get("vnp_TxnRef"))
	params := map[string]string{}
	for k := range v {
		params[k] = v.Get(k)
	}
	params["vnp_SecureHash"] = gw.ComputeHmacSHA512(vnpSecret, gw.BuildVNPaySignData(v))
	return params
}

// momoIPN dung IPN MoMo: orderId / requestId la ma ta gui di, transId la ma giao dich do MoMo cap.
func momoIPN(o order, pay app.InitiatePaymentOutput, amount int64, transID string) map[string]string {
	p := map[string]string{
		"accessKey": momoAccess, "amount": strconv.FormatInt(amount, 10), "extraData": "", "message": "Successful.",
		"orderId": o.ID, "orderInfo": "Thanh toan ve EventFlow don hang " + o.ID, "orderType": "momo_wallet",
		"partnerCode": "MOMOTEST", "payType": "qr", "requestId": pay.PaymentID,
		"responseTime": strconv.FormatInt(time.Now().UnixMilli(), 10), "resultCode": "0", "transId": transID,
	}
	raw := fmt.Sprintf("accessKey=%s&amount=%s&extraData=%s&message=%s&orderId=%s&orderInfo=%s&orderType=%s&partnerCode=%s&payType=%s&requestId=%s&responseTime=%s&resultCode=%s&transId=%s",
		p["accessKey"], p["amount"], p["extraData"], p["message"], p["orderId"], p["orderInfo"], p["orderType"],
		p["partnerCode"], p["payType"], p["requestId"], p["responseTime"], p["resultCode"], p["transId"])
	p["signature"] = gw.ComputeHmacSHA256(momoSecret, raw)
	return p
}

// requirePaid kiem don da PAID voi dung mot payment SUCCEEDED va dung mot outbox order.paid.
func (e *env) requirePaid(t *testing.T, orderID string) {
	t.Helper()
	if s := e.status(t, orderID); s != "PAID" {
		t.Fatalf("trang thai don = %s, muon PAID", s)
	}
	if n := e.int(t, `SELECT count(*)::int FROM payments WHERE order_id = $1 AND status = 'SUCCEEDED'`, orderID); n != 1 {
		t.Fatalf("payment SUCCEEDED = %d, muon 1", n)
	}
	if n := e.outbox(t, orderID, "order.paid"); n != 1 {
		t.Fatalf("outbox order.paid = %d, muon 1", n)
	}
}

// TC-PM-01: khoi tao thanh toan chuyen don HELD -> PAYMENT_PENDING va ghi dung mot payment PENDING.
func TestThanhToan_KhoiTaoChuyenPaymentPending(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 2)
	pay := e.initiate(t, o, domain.ProviderSandbox)

	if s := e.status(t, o.ID); s != "PAYMENT_PENDING" {
		t.Fatalf("trang thai don = %s, muon PAYMENT_PENDING", s)
	}
	if got := e.str(t, `SELECT status || '/' || amount_cents || '/' || provider_txn_id FROM payments WHERE id = $1`, pay.PaymentID); got != "PENDING/1000000/"+pay.ProviderTxnID {
		t.Fatalf("payment = %s", got)
	}
}

// TC-PM-02: khong khoi tao duoc khi het han giu ghe hoac sai so tien; don van HELD, khong co payment.
func TestThanhToan_TuChoiKhiHetHanHoacSaiSoTien(t *testing.T) {
	e := setup(t)
	uc := app.NewInitiatePaymentUseCase(e.repo, e.registry, port.SystemClock{}, uuidGen{}, e.log)

	o := e.newOrder(t, 1)
	if _, err := uc.Execute(e.ctx, app.InitiatePaymentInput{EventID: o.EventID, OrderID: o.ID, AmountCents: price - 1,
		Method: domain.ProviderSandbox}); err == nil {
		t.Fatal("sai so tien ma van khoi tao duoc")
	}
	expired := e.newOrder(t, 1)
	e.exec(t, `UPDATE orders SET expires_at = now() - interval '1 second' WHERE id = $1`, expired.ID)
	if _, err := uc.Execute(e.ctx, app.InitiatePaymentInput{EventID: expired.EventID, OrderID: expired.ID, AmountCents: price,
		Method: domain.ProviderSandbox}); err == nil {
		t.Fatal("het han giu ghe ma van khoi tao duoc")
	}
	for _, id := range []string{o.ID, expired.ID} {
		if s := e.status(t, id); s != "HELD" {
			t.Errorf("don %s: trang thai %s, muon HELD", id, s)
		}
		if n := e.int(t, `SELECT count(*)::int FROM payments WHERE order_id = $1`, id); n != 0 {
			t.Errorf("don %s: co %d payment", id, n)
		}
	}
}

// TC-PM-03: webhook thanh cong (sandbox) -> PAID, payment SUCCEEDED, mot outbox order.paid.
func TestThanhToan_WebhookSandboxThanhCong(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 2)
	pay := e.initiate(t, o, domain.ProviderSandbox)

	res, err := e.webhook(domain.ProviderSandbox, sandboxCallback(o, pay, "SUCCESS"))
	if err != nil || res.AlreadyDone {
		t.Fatalf("webhook: already=%v err=%v", res.AlreadyDone, err)
	}
	e.requirePaid(t, o.ID)
	if n := e.int(t, `SELECT count(*)::int FROM payments WHERE order_id = $1`, o.ID); n != 1 {
		t.Fatalf("so payment = %d, muon 1 (ban ghi PENDING phai duoc cap nhat, khong chen them)", n)
	}
}

// TC-PM-04 (BR-O6): webhook lap lai -- tuan tu va 20 ban dong thoi -- chi ghi nhan mot lan.
func TestThanhToan_WebhookLapLaiExactlyOnce(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 1)
	pay := e.initiate(t, o, domain.ProviderSandbox)
	cb := sandboxCallback(o, pay, "SUCCESS")

	const n = 20
	var wg sync.WaitGroup
	errs := make([]error, n)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = e.webhook(domain.ProviderSandbox, cb)
		}()
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("webhook %d: %v", i, err)
		}
	}
	res, err := e.webhook(domain.ProviderSandbox, cb)
	if err != nil || !res.AlreadyDone {
		t.Fatalf("webhook lan cuoi: already=%v err=%v", res.AlreadyDone, err)
	}
	e.requirePaid(t, o.ID)
}

// TC-PM-05: webhook bao that bai -> payment FAILED, don khong thanh PAID, khong co outbox order.paid.
func TestThanhToan_WebhookThatBaiKhongThanhPaid(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 1)
	pay := e.initiate(t, o, domain.ProviderSandbox)

	if _, err := e.webhook(domain.ProviderSandbox, sandboxCallback(o, pay, "FAILED")); err != nil {
		t.Fatal(err)
	}
	if s := e.status(t, o.ID); s != "PAYMENT_PENDING" {
		t.Fatalf("trang thai don = %s, muon PAYMENT_PENDING (cho doi soat)", s)
	}
	if s := e.str(t, `SELECT status FROM payments WHERE id = $1`, pay.PaymentID); s != "FAILED" {
		t.Fatalf("payment = %s, muon FAILED", s)
	}
	if n := e.outbox(t, o.ID, "order.paid"); n != 0 {
		t.Fatalf("outbox order.paid = %d, muon 0", n)
	}
}

// TC-PM-06: chu ky sai bi tu choi, khong doi gi trong DB.
func TestThanhToan_ChuKySaiBiTuChoi(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 1)
	pay := e.initiate(t, o, domain.ProviderVNPay)
	ipn := vnpayIPN(t, pay, price, gwTxn("14000006"))
	ipn["vnp_Amount"] = "100" // sua so tien sau khi ky

	if _, err := e.webhook(domain.ProviderVNPay, ipn); err == nil {
		t.Fatal("IPN bi sua so tien ma khong bi tu choi")
	}
	if s := e.status(t, o.ID); s != "PAYMENT_PENDING" {
		t.Fatalf("trang thai don = %s", s)
	}
}

// TC-PM-07: IPN VNPay thanh cong voi bo truong cong that gui ve -> don PAID.
func TestThanhToan_IPNVNPayThanhCong(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 2)
	pay := e.initiate(t, o, domain.ProviderVNPay)

	res, err := e.webhook(domain.ProviderVNPay, vnpayIPN(t, pay, int64(price*2), gwTxn("14000007")))
	if err != nil {
		t.Fatalf("IPN VNPay hop le bi loi: %v (order_id use case doc duoc: %q)", err, res.OrderID)
	}
	e.requirePaid(t, o.ID)
}

// TC-PM-08: IPN MoMo thanh cong voi bo truong cong that gui ve -> don PAID.
func TestThanhToan_IPNMoMoThanhCong(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 1)
	pay := e.initiate(t, o, domain.ProviderMoMo)

	if _, err := e.webhook(domain.ProviderMoMo, momoIPN(o, pay, price, gwTxn("4100000008"))); err != nil {
		t.Fatalf("IPN MoMo hop le bi loi: %v", err)
	}
	e.requirePaid(t, o.ID)
}

// TC-PM-09 (BR-O6): webhook den truoc khi co don -> luu payment_inbox (lap lai khong nhan ban); khi don
// xuat hien, replay chuyen don PAID dung mot lan.
func TestThanhToan_WebhookTruocKhiCoDonLuuInboxRoiReplay(t *testing.T) {
	e := setup(t)
	ev, tt := e.seedEvent(t)
	future := uuid.NewString()
	txn := "sbx_early_" + future
	cb := map[string]string{"order_id": future, "provider_txn_id": txn, "status": "SUCCESS",
		"amount_cents": strconv.Itoa(price), "timestamp": time.Now().UTC().Format(time.RFC3339)}

	for range 2 {
		res, err := e.webhook(domain.ProviderSandbox, cb)
		if err != nil || !res.StoredInInbox {
			t.Fatalf("webhook truoc khi co don: inbox=%v err=%v", res.StoredInInbox, err)
		}
	}
	if n := e.int(t, `SELECT count(*)::int FROM payment_inbox WHERE provider_txn_id = $1`, txn); n != 1 {
		t.Fatalf("inbox = %d dong, muon 1", n)
	}

	o := e.seedHeldOrderID(t, future, ev, tt, 1) // don xuat hien voi dung id webhook da bao
	replay := app.NewReplayPaymentInboxUseCase(e.repo, port.SystemClock{}, e.log)
	for range 2 {
		if _, err := replay.Execute(e.ctx, 500); err != nil {
			t.Fatal(err)
		}
	}
	e.requirePaid(t, o.ID)
	if n := e.int(t, `SELECT count(*)::int FROM payment_inbox WHERE provider_txn_id = $1 AND processed_at IS NOT NULL`, txn); n != 1 {
		t.Fatal("ban ghi inbox chua duoc danh dau da xu ly")
	}
}

// staleBy day don PAYMENT_PENDING ve qua khu de doi soat nhin thay.
func (e *env) staleBy(t *testing.T, orderID string, d time.Duration) {
	t.Helper()
	e.exec(t, `UPDATE orders SET updated_at = now() - $2::interval, created_at = now() - $2::interval WHERE id = $1`,
		orderID, fmt.Sprintf("%d seconds", int(d.Seconds())))
}

func (e *env) reconcile(t *testing.T) domain.ReconciliationResult {
	t.Helper()
	res, err := app.NewReconcileStaleOrdersUseCase(e.repo, e.registry, port.SystemClock{}, nil, e.log).Execute(e.ctx, 500)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TC-PM-10: don treo qua 15 phut, cong bao chua thu tien -> CANCELLED, tra kho dung mot lan, payment
// FAILED, mot outbox hold.released; don moi hon 15 phut khong bi dung toi; webhook den muon khong hoi
// sinh don da huy.
func TestThanhToan_DoiSoatHuyDonTreoTraKhoMotLan(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 3)
	pay := e.initiate(t, o, domain.ProviderSandbox)
	young := e.seedHeldOrder(t, o.EventID, o.TicketTypeID, 1)
	e.initiate(t, young, domain.ProviderSandbox)
	e.sandbox.SetQueryStatus(o.ID, domain.StatusFailed)
	e.sandbox.SetQueryStatus(young.ID, domain.StatusFailed)
	e.staleBy(t, o.ID, 16*time.Minute)

	before := e.available(t, o.TicketTypeID) // 10 - 3 - 1 = 6
	for range 3 {
		e.reconcile(t)
	}
	if s := e.status(t, o.ID); s != "CANCELLED" {
		t.Fatalf("don treo: %s, muon CANCELLED", s)
	}
	if got := e.available(t, o.TicketTypeID); got != before+3 {
		t.Fatalf("ton kho = %d, muon %d (tra dung 3 ve mot lan)", got, before+3)
	}
	if s := e.str(t, `SELECT status FROM payments WHERE id = $1`, pay.PaymentID); s != "FAILED" {
		t.Fatalf("payment = %s, muon FAILED", s)
	}
	if n := e.outbox(t, o.ID, "hold.released"); n != 1 {
		t.Fatalf("outbox hold.released = %d, muon 1", n)
	}
	if s := e.status(t, young.ID); s != "PAYMENT_PENDING" {
		t.Fatalf("don moi 0 phut bi dung toi: %s", s)
	}

	_, _ = e.webhook(domain.ProviderSandbox, sandboxCallback(o, pay, "SUCCESS"))
	if s := e.status(t, o.ID); s != "CANCELLED" {
		t.Fatalf("webhook den muon hoi sinh don da huy (va da tra kho): %s", s)
	}
}

// TC-PM-11: don treo nhung cong bao DA thu tien -> doi soat tu chua thanh PAID, khong tra kho.
func TestThanhToan_DoiSoatTuChuaThanhPaid(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 2)
	e.initiate(t, o, domain.ProviderSandbox)
	e.sandbox.SetQueryStatus(o.ID, domain.StatusSucceeded)
	e.staleBy(t, o.ID, 16*time.Minute)
	before := e.available(t, o.TicketTypeID)

	e.reconcile(t)
	e.reconcile(t)
	e.requirePaid(t, o.ID)
	if got := e.available(t, o.TicketTypeID); got != before {
		t.Fatalf("ton kho doi tu %d thanh %d", before, got)
	}
}

// TC-PM-12: webhook thanh cong va doi soat huy chay dong thoi -- mot trong hai thang, khong bao gio
// "PAID ma kho da tra" (ban 2 lan mot ghe).
func TestThanhToan_WebhookDuaVoiDoiSoat(t *testing.T) {
	e := setup(t)
	for i := range 20 {
		o := e.newOrder(t, 2)
		pay := e.initiate(t, o, domain.ProviderSandbox)
		e.sandbox.SetQueryStatus(o.ID, domain.StatusFailed)
		e.staleBy(t, o.ID, 16*time.Minute)

		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, _ = e.webhook(domain.ProviderSandbox, sandboxCallback(o, pay, "SUCCESS"))
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = app.NewReconcileStaleOrdersUseCase(e.repo, e.registry, port.SystemClock{}, nil, e.log).Execute(e.ctx, 500)
		}()
		close(start)
		wg.Wait()

		s, avail := e.status(t, o.ID), e.available(t, o.TicketTypeID)
		switch {
		case s == "PAID" && avail == 8:
		case s == "CANCELLED" && avail == 10:
		default:
			t.Fatalf("vong %d: trang thai %s, ton kho %d -- muon (PAID, 8) hoac (CANCELLED, 10)", i, s, avail)
		}
	}
}

// TC-PM-13: khach mo trang VNPay / MoMo roi bo di (khong tra tien, khong co IPN). Qua 15 phut, doi soat
// hoi cong; chua xac minh duoc la da thu tien thi KHONG duoc chuyen don sang PAID (se phat ve mien phi),
// ma huy don va tra kho de khach giu ghe lai duoc (chot sau DEF-PM-03).
func TestThanhToan_DoiSoatKhongChoPaidKhiKhachBoDi(t *testing.T) {
	for _, method := range []domain.Provider{domain.ProviderVNPay, domain.ProviderMoMo} {
		t.Run(string(method), func(t *testing.T) {
			e := setup(t)
			o := e.newOrder(t, 2)
			e.initiate(t, o, method)
			e.staleBy(t, o.ID, 16*time.Minute)

			before := e.available(t, o.TicketTypeID)

			e.reconcile(t)
			if s := e.status(t, o.ID); s != "CANCELLED" {
				t.Fatalf("khach chua tra tien, don sau doi soat = %s, muon CANCELLED (%s)", s, method)
			}
			if got := e.available(t, o.TicketTypeID); got != before+2 {
				t.Fatalf("ton kho = %d, muon %d (tra 2 ve)", got, before+2)
			}
		})
	}
}

// resignVNPay ky lai IPN VNPay sau khi doi truong.
func resignVNPay(p map[string]string) map[string]string {
	v := url.Values{}
	for k, val := range p {
		if k != "vnp_SecureHash" {
			v.Set(k, val)
		}
	}
	p["vnp_SecureHash"] = gw.ComputeHmacSHA512(vnpSecret, gw.BuildVNPaySignData(v))
	return p
}

// TC-PM-14 (BR-O6): VNPay gui lai cung IPN (VNPay thu lai khi khong nhan duoc phan hoi) -> lan hai la
// no-op; chi mot payment, mang ma giao dich cua VNPay. IPN that bai den sau khong ha payment da thanh cong.
func TestThanhToan_IPNVNPayLapLaiChiGhiMotLan(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 1)
	pay := e.initiate(t, o, domain.ProviderVNPay)
	txn := gwTxn("14000014")
	ipn := vnpayIPN(t, pay, price, txn)

	if _, err := e.webhook(domain.ProviderVNPay, ipn); err != nil {
		t.Fatal(err)
	}
	res, err := e.webhook(domain.ProviderVNPay, ipn)
	if err != nil || !res.AlreadyDone {
		t.Fatalf("IPN lan hai: already=%v err=%v", res.AlreadyDone, err)
	}
	e.requirePaid(t, o.ID)
	if got := e.str(t, `SELECT string_agg(id::text || '/' || provider_txn_id, ',') FROM payments WHERE order_id = $1`, o.ID); got != pay.PaymentID+"/"+txn {
		t.Fatalf("payments cua don = %s, muon %s/%s", got, pay.PaymentID, txn)
	}

	// IPN that bai (ma giao dich khac) den sau khong duoc ha payment da SUCCEEDED, don van PAID.
	late := vnpayIPN(t, pay, price, gwTxn("14000114"))
	late["vnp_ResponseCode"] = "24"
	if _, err := e.webhook(domain.ProviderVNPay, resignVNPay(late)); err != nil {
		t.Fatalf("IPN that bai den muon: %v", err)
	}
	e.requirePaid(t, o.ID)
	if s := e.str(t, `SELECT status FROM payments WHERE id = $1`, pay.PaymentID); s != "SUCCEEDED" {
		t.Fatalf("payment da thanh toan bi doi thanh %s", s)
	}
}

// TC-PM-15: IPN VNPay bao that bai (khach huy o trang VNPay, vnp_ResponseCode = 24) -> payment FAILED,
// don khong thanh PAID.
func TestThanhToan_IPNVNPayThatBai(t *testing.T) {
	e := setup(t)
	o := e.newOrder(t, 1)
	pay := e.initiate(t, o, domain.ProviderVNPay)
	ipn := vnpayIPN(t, pay, price, gwTxn("14000015"))
	ipn["vnp_ResponseCode"] = "24"
	ipn["vnp_TransactionStatus"] = "02"

	if _, err := e.webhook(domain.ProviderVNPay, resignVNPay(ipn)); err != nil {
		t.Fatalf("IPN that bai: %v", err)
	}
	if s := e.status(t, o.ID); s != "PAYMENT_PENDING" {
		t.Fatalf("trang thai don = %s, muon PAYMENT_PENDING", s)
	}
	if got := e.str(t, `SELECT string_agg(status, ',') FROM payments WHERE order_id = $1`, o.ID); got != "FAILED" {
		t.Fatalf("payments cua don = %s, muon dung mot FAILED", got)
	}
}

// gwTxn tao ma giao dich cua cong, duy nhat moi lan chay: Postgres dung chung ca tien trinh, nen chay lap
// (-count=N) voi ma co dinh se va UNIQUE (provider, provider_txn_id) cua lan truoc. Cong that khong cap
// trung ma.
func gwTxn(prefix string) string {
	return prefix + strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)
}
