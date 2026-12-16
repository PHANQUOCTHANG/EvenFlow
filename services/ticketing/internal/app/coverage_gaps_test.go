package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/authx"
	"github.com/eventflow/eventflow/services/ticketing/internal/app"
	"github.com/eventflow/eventflow/services/ticketing/internal/domain"
	"github.com/eventflow/eventflow/services/ticketing/internal/port"
)

// failSigner la QRSigner luon loi khi ky, de kiem tra duong loi cua use case phat ve.
type failSigner struct{ err error }

func (f failSigner) Sign(authx.TicketClaims) (string, string, error) { return "", "", f.err }
func (f failSigner) Verify(string) (authx.TicketClaims, error)       { return authx.TicketClaims{}, f.err }

func paidOrder(exp time.Time, items ...port.OrderIssuanceItem) port.OrderIssuanceInfo {
	return port.OrderIssuanceInfo{
		OrderID: "o-1", EventID: "ev-1", IdentityID: "u-1", Status: "PAID",
		ExpiresAt: exp, Items: items,
	}
}

func TestIssueTickets_MissingOrderIDRejectedWithoutTouchingRepo(t *testing.T) {
	called := false
	repo := &mockTicketRepo{getOrderFn: func(context.Context, string) (port.OrderIssuanceInfo, error) {
		called = true
		return port.OrderIssuanceInfo{}, nil
	}}
	_, err := app.NewIssueTicketsUseCase(repo, testSigner(t), discardLogger()).Execute(context.Background(), port.IssueTicketsParams{})
	if err == nil || called {
		t.Fatalf("empty order_id must fail before any repo call, err=%v called=%v", err, called)
	}
}

func TestIssueTickets_GetOrderErrorPropagated(t *testing.T) {
	repo := &mockTicketRepo{getOrderFn: func(context.Context, string) (port.OrderIssuanceInfo, error) {
		return port.OrderIssuanceInfo{}, domain.ErrOrderNotFound
	}}
	_, err := app.NewIssueTicketsUseCase(repo, testSigner(t), discardLogger()).Execute(context.Background(), port.IssueTicketsParams{OrderID: "x"})
	if !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("want ErrOrderNotFound, got %v", err)
	}
}

func TestIssueTickets_IssuedOrderReadErrorIsReported(t *testing.T) {
	boom := errors.New("pg down")
	repo := paidOrderRepo("ISSUED")
	repo.getTicketsByOrderFn = func(context.Context, string) ([]domain.Ticket, error) { return nil, boom }
	_, err := app.NewIssueTicketsUseCase(repo, testSigner(t), discardLogger()).Execute(context.Background(), port.IssueTicketsParams{OrderID: "o-1"})
	if !errors.Is(err, boom) {
		t.Fatalf("want wrapped repo error, got %v", err)
	}
}

// Don ISSUED nhung khong co ve nao trong DB (du lieu lech): khong duoc phat ve moi, tra ErrOrderNotPaid.
func TestIssueTickets_IssuedOrderWithoutTicketsIsNotReissued(t *testing.T) {
	issued := false
	repo := paidOrderRepo("ISSUED")
	repo.getTicketsByOrderFn = func(context.Context, string) ([]domain.Ticket, error) { return nil, nil }
	repo.issueTicketsTxFn = func(context.Context, port.OrderIssuanceInfo, []domain.Ticket, string) (bool, error) {
		issued = true
		return false, nil
	}
	_, err := app.NewIssueTicketsUseCase(repo, testSigner(t), discardLogger()).Execute(context.Background(), port.IssueTicketsParams{OrderID: "o-1"})
	if !errors.Is(err, domain.ErrOrderNotPaid) || issued {
		t.Fatalf("want ErrOrderNotPaid and no issuance, err=%v issued=%v", err, issued)
	}
}

// Ve da phat hanh cua don ISSUED duoc ky lai voi han QR cua don (neu co) va id cua chinh ve do.
func TestIssueTickets_IdempotentReplayResignsClaimsWithOrderExpiry(t *testing.T) {
	exp := time.Now().Add(48 * time.Hour).Truncate(time.Second)
	created := time.Now().Add(-time.Hour).Truncate(time.Second)
	repo := paidOrderRepo("ISSUED")
	base := repo.getOrderFn
	repo.getOrderFn = func(ctx context.Context, id string) (port.OrderIssuanceInfo, error) {
		o, err := base(ctx, id)
		o.ExpiresAt = exp
		return o, err
	}
	repo.getTicketsByOrderFn = func(context.Context, string) ([]domain.Ticket, error) {
		return []domain.Ticket{{ID: "t-9", OrderID: "o-1", TicketTypeID: "tt", JTI: "jti-9", CreatedAt: created}}, nil
	}
	signer := testSigner(t)
	res, err := app.NewIssueTicketsUseCase(repo, signer, discardLogger()).Execute(context.Background(), port.IssueTicketsParams{OrderID: "o-1"})
	if err != nil || !res.AlreadyIssued || len(res.Tickets) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	claims, err := signer.Verify(res.Tickets[0].QRPayload)
	if err != nil {
		t.Fatalf("replayed QR must verify: %v", err)
	}
	if claims.TicketID != "t-9" || claims.JTI != "jti-9" || claims.EventID != "ev-1" || claims.IdentityID != "u-1" ||
		claims.ExpiresAt != exp.Unix() || claims.IssuedAt != created.Unix() {
		t.Fatalf("unexpected claims %+v", claims)
	}
}

func TestIssueTickets_WithClockControlsIssuedAtAndExpiryClaim(t *testing.T) {
	fixed := time.Now().UTC().Add(time.Hour).Truncate(time.Second) // tuong lai de signer that con coi QR la hop le
	exp := fixed.Add(72 * time.Hour)
	var saved []domain.Ticket
	repo := &mockTicketRepo{
		getOrderFn: func(context.Context, string) (port.OrderIssuanceInfo, error) {
			return paidOrder(exp, port.OrderIssuanceItem{TicketTypeID: "tt", Quantity: 2}), nil
		},
		issueTicketsTxFn: func(_ context.Context, _ port.OrderIssuanceInfo, ts []domain.Ticket, _ string) (bool, error) {
			saved = ts
			return false, nil
		},
	}
	signer := testSigner(t)
	uc := app.NewIssueTicketsUseCase(repo, signer, discardLogger()).
		WithClock(func() time.Time { return fixed }).
		WithClock(nil) // nil phai bi bo qua, khong lam mat dong ho da set
	res, err := uc.Execute(context.Background(), port.IssueTicketsParams{OrderID: "o-1"})
	if err != nil || len(res.Tickets) != 2 || len(saved) != 2 {
		t.Fatalf("res=%+v err=%v saved=%d", res, err, len(saved))
	}
	for _, tk := range res.Tickets {
		if !tk.CreatedAt.Equal(fixed) {
			t.Errorf("CreatedAt=%v want %v", tk.CreatedAt, fixed)
		}
		claims, vErr := signer.Verify(tk.QRPayload)
		if vErr != nil {
			t.Fatal(vErr)
		}
		if claims.IssuedAt != fixed.Unix() || claims.ExpiresAt != exp.Unix() {
			t.Errorf("claims times %+v", claims)
		}
	}
}

func TestIssueTickets_SignerFailureAbortsBeforeAnyWrite(t *testing.T) {
	wrote := false
	repo := paidOrderRepo("PAID")
	repo.issueTicketsTxFn = func(context.Context, port.OrderIssuanceInfo, []domain.Ticket, string) (bool, error) {
		wrote = true
		return false, nil
	}
	sErr := errors.New("hsm unavailable")
	_, err := app.NewIssueTicketsUseCase(repo, failSigner{err: sErr}, discardLogger()).Execute(context.Background(), port.IssueTicketsParams{OrderID: "o-1"})
	if !errors.Is(err, sErr) || wrote {
		t.Fatalf("want signer error and no write, err=%v wrote=%v", err, wrote)
	}
}

func TestIssueTickets_TxErrorPropagatedAndHoldsNotConsumed(t *testing.T) {
	txErr := errors.New("tx rollback")
	repo := paidOrderRepo("PAID")
	repo.issueTicketsTxFn = func(context.Context, port.OrderIssuanceInfo, []domain.Ticket, string) (bool, error) {
		return false, txErr
	}
	gate := &fakeConsumer{}
	uc := app.NewIssueTicketsUseCase(repo, testSigner(t), discardLogger()).
		WithHoldCleanup(fakeHoldLister{ids: []string{"abc"}}, gate)
	_, err := uc.Execute(context.Background(), port.IssueTicketsParams{OrderID: "o-1"})
	if !errors.Is(err, txErr) {
		t.Fatalf("want tx error, got %v", err)
	}
	if len(gate.calls) != 0 {
		t.Fatalf("holds must not be consumed when issuance failed, got %v", gate.calls)
	}
}

// Hai worker cung phat ve: ben thua doc lai ve cua ben thang, khong tao trung (AC-3).
func TestIssueTickets_ConcurrentIssuerReturnsWinnersTickets(t *testing.T) {
	exp := time.Now().Add(time.Hour)
	winner := domain.Ticket{ID: "winner-1", OrderID: "o-1", TicketTypeID: "tt", JTI: "winner-jti", CreatedAt: time.Now().Add(-time.Second)}
	repo := &mockTicketRepo{
		getOrderFn: func(context.Context, string) (port.OrderIssuanceInfo, error) {
			return paidOrder(exp, port.OrderIssuanceItem{TicketTypeID: "tt", Quantity: 1}), nil
		},
		issueTicketsTxFn: func(context.Context, port.OrderIssuanceInfo, []domain.Ticket, string) (bool, error) {
			return true, nil
		},
		getTicketsByOrderFn: func(context.Context, string) ([]domain.Ticket, error) {
			return []domain.Ticket{winner}, nil
		},
	}
	signer := testSigner(t)
	gate := &fakeConsumer{}
	uc := app.NewIssueTicketsUseCase(repo, signer, discardLogger()).WithHoldCleanup(fakeHoldLister{ids: []string{"H-1"}}, gate)
	res, err := uc.Execute(context.Background(), port.IssueTicketsParams{OrderID: "o-1"})
	if err != nil || !res.AlreadyIssued || len(res.Tickets) != 1 || res.Tickets[0].ID != "winner-1" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	claims, vErr := signer.Verify(res.Tickets[0].QRPayload)
	if vErr != nil || claims.JTI != "winner-jti" || claims.ExpiresAt != exp.Unix() {
		t.Fatalf("claims=%+v err=%v", claims, vErr)
	}
	if len(gate.calls) != 1 || gate.calls[0] != "ev-1/h1" {
		t.Fatalf("holds still must be consumed, got %v", gate.calls)
	}
}

// Neu doc lai ve cua ben thang that bai, van bao already_issued voi ve vua sinh (khong tra loi).
func TestIssueTickets_ConcurrentIssuerReadFailureKeepsAlreadyIssuedFlag(t *testing.T) {
	repo := paidOrderRepo("PAID")
	repo.issueTicketsTxFn = func(context.Context, port.OrderIssuanceInfo, []domain.Ticket, string) (bool, error) {
		return true, nil
	}
	repo.getTicketsByOrderFn = func(context.Context, string) ([]domain.Ticket, error) { return nil, errors.New("pg") }
	res, err := app.NewIssueTicketsUseCase(repo, testSigner(t), discardLogger()).Execute(context.Background(), port.IssueTicketsParams{OrderID: "o-1"})
	if err != nil || !res.AlreadyIssued || len(res.Tickets) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

// ---------- ops queries ----------

type opsFake struct {
	tiers    []port.TierInventoryRow
	tiersErr error
	sales    port.SalesRows
	salesErr error
	owner    string
	ownerErr error
}

func (o opsFake) EventExists(context.Context, string) (bool, error) { return true, nil }
func (o opsFake) EventOwner(context.Context, string) (string, error) {
	return o.owner, o.ownerErr
}
func (o opsFake) TierInventory(context.Context, string) ([]port.TierInventoryRow, error) {
	return o.tiers, o.tiersErr
}
func (o opsFake) EventSales(context.Context, string) (port.SalesRows, error) {
	return o.sales, o.salesErr
}

func TestGetOpsInventory_ReturnsRowsAndNeverNil(t *testing.T) {
	rows := []port.TierInventoryRow{{TicketTypeID: "a", Quota: 10, Available: 4, Held: 2, Paid: 3, Issued: 1}}
	got, err := app.NewGetOpsInventory(opsFake{tiers: rows}).Execute(context.Background(), "ev")
	if err != nil || len(got) != 1 || got[0] != rows[0] {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	empty, err := app.NewGetOpsInventory(opsFake{}).Execute(context.Background(), "ev")
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("no tiers must give empty non-nil slice (JSON [] not null), got %#v err=%v", empty, err)
	}
}

func TestGetOpsInventory_ErrorPropagated(t *testing.T) {
	boom := errors.New("pg")
	got, err := app.NewGetOpsInventory(opsFake{tiersErr: boom}).Execute(context.Background(), "ev")
	if !errors.Is(err, boom) || got != nil {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestGetOrganizerSales_EventSalesErrorPropagated(t *testing.T) {
	boom := errors.New("pg")
	if _, err := app.NewGetOrganizerSales(opsFake{salesErr: boom}).Execute(context.Background(), "ev"); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
}

func TestGetOrganizerSales_OwnerLookupErrorPropagated(t *testing.T) {
	boom := errors.New("pg")
	if _, err := app.NewGetOrganizerSales(opsFake{ownerErr: boom}).Execute(context.Background(), "ev"); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
}

func TestGetOrganizerSales_NoTiersGivesEmptySlicesAndZeroTotals(t *testing.T) {
	got, err := app.NewGetOrganizerSales(opsFake{sales: port.SalesRows{OrganizerID: "org"}}).Execute(context.Background(), "ev")
	if err != nil {
		t.Fatal(err)
	}
	if got.Tiers == nil || got.Payments == nil || len(got.Tiers) != 0 || len(got.Payments) != 0 {
		t.Fatalf("slices must be empty non-nil: %#v", got)
	}
	if got.Totals != (app.SalesTotals{}) {
		t.Fatalf("totals must be zero, got %+v", got.Totals)
	}
}

// Neu reader da tra san nhom "unknown", phan du phai duoc cong don vao do (khong tao nhom unknown thu hai).
func TestGetOrganizerSales_ExistingUnknownGroupAbsorbsRemainder(t *testing.T) {
	r := opsFake{sales: port.SalesRows{
		OrganizerID: "org",
		PaidOrders:  5,
		Tiers:       []port.TierSalesRow{{Sold: 5, RevenueCents: 1000}},
		Payments: []port.PaymentRow{
			{Provider: "vnpay", Orders: 2, AmountCents: 600},
			{Provider: app.UnknownProvider, Orders: 1, AmountCents: 100},
		},
	}}
	got, err := app.NewGetOrganizerSales(r).Execute(context.Background(), "ev")
	if err != nil {
		t.Fatal(err)
	}
	var unknowns, orders int
	var amount int64
	for _, p := range got.Payments {
		if p.Provider == app.UnknownProvider {
			unknowns++
			if p.Orders != 3 || p.AmountCents != 400 {
				t.Fatalf("unknown group = %+v, want 3 orders / 400", p)
			}
		}
		orders += p.Orders
		amount += p.AmountCents
	}
	if unknowns != 1 || orders != 5 || amount != 1000 {
		t.Fatalf("unknowns=%d orders=%d amount=%d payments=%+v", unknowns, orders, amount, got.Payments)
	}
}

func TestGetOrganizerSales_EqualAmountsSortedByProviderName(t *testing.T) {
	r := opsFake{sales: port.SalesRows{
		OrganizerID: "org",
		PaidOrders:  2,
		Tiers:       []port.TierSalesRow{{Sold: 2, RevenueCents: 200}},
		Payments: []port.PaymentRow{
			{Provider: "zalopay", Orders: 1, AmountCents: 100},
			{Provider: "momo", Orders: 1, AmountCents: 100},
		},
	}}
	got, err := app.NewGetOrganizerSales(r).Execute(context.Background(), "ev")
	if err != nil || len(got.Payments) != 2 || got.Payments[0].Provider != "momo" || got.Payments[1].Provider != "zalopay" {
		t.Fatalf("got=%+v err=%v", got.Payments, err)
	}
}

// ---------- orders ----------

func TestGetOrder_IssuedOrderTicketReadErrorIsWrapped(t *testing.T) {
	boom := errors.New("pg")
	lister := &errTicketLister{err: boom}
	uc := app.NewGetOrder(&fakeOrders{view: port.OrderView{OrderID: "o1", Status: "ISSUED"}}, lister)
	d, err := uc.Execute(context.Background(), "o1", "u1")
	if !errors.Is(err, boom) || len(d.Tickets) != 0 || d.Order.OrderID != "" {
		t.Fatalf("want wrapped error and empty details, got %+v err=%v", d, err)
	}
}

type errTicketLister struct{ err error }

func (e *errTicketLister) GetTicketsByOrderID(context.Context, string) ([]domain.Ticket, error) {
	return nil, e.err
}

// ---------- verify ticket ----------

func TestVerifyTicket_EmptyPayloadRejectedWithMessage(t *testing.T) {
	res, err := app.NewVerifyTicketUseCase(&mockTicketRepo{}, testSigner(t), discardLogger()).Execute(context.Background(), port.VerifyTicketParams{})
	if err == nil || res.Valid || res.Message == "" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func signedTicket(t *testing.T, signer port.QRSigner) (string, authx.TicketClaims) {
	t.Helper()
	claims := authx.TicketClaims{
		TicketID: "tk-1", OrderID: "o-1", EventID: "ev-1", JTI: "jti-1",
		IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}
	qr, _, err := signer.Sign(claims)
	if err != nil {
		t.Fatal(err)
	}
	return qr, claims
}

func TestVerifyTicket_RepoErrorIsNotMaskedAsInvalidTicket(t *testing.T) {
	signer := testSigner(t)
	qr, _ := signedTicket(t, signer)
	boom := errors.New("pg down")
	repo := &mockTicketRepo{getTicketByJTIFn: func(context.Context, string) (domain.Ticket, error) { return domain.Ticket{}, boom }}
	res, err := app.NewVerifyTicketUseCase(repo, signer, discardLogger()).Execute(context.Background(), port.VerifyTicketParams{QRPayload: qr})
	if !errors.Is(err, boom) || errors.Is(err, domain.ErrTicketNotFound) || res.Valid {
		t.Fatalf("infra error must surface as-is (not 'ticket not found'), res=%+v err=%v", res, err)
	}
}

func TestVerifyTicket_UnknownStatusRejected(t *testing.T) {
	signer := testSigner(t)
	qr, c := signedTicket(t, signer)
	repo := &mockTicketRepo{getTicketByJTIFn: func(context.Context, string) (domain.Ticket, error) {
		return domain.Ticket{ID: c.TicketID, OrderID: c.OrderID, JTI: c.JTI, Status: domain.TicketStatus("WEIRD")}, nil
	}}
	res, err := app.NewVerifyTicketUseCase(repo, signer, discardLogger()).Execute(context.Background(), port.VerifyTicketParams{QRPayload: qr})
	if !errors.Is(err, domain.ErrInvalidTicketStatus) || res.Valid || res.Message == "" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
