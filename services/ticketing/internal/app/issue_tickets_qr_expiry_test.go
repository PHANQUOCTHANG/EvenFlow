package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/authx"
	"github.com/eventflow/eventflow/services/ticketing/internal/app"
	"github.com/eventflow/eventflow/services/ticketing/internal/domain"
	"github.com/eventflow/eventflow/services/ticketing/internal/port"
)

// DEF-OL-01: QR ve khong duoc lay han giu ghe (orders.expires_at, BR-O2) lam han vao cua. Ca ba duong
// ky QR deu phai cho QR khong gioi han, quet duoc vao ngay su kien (30 ngay sau).
func TestIssueTickets_QRKhongLayHanGiuGhe(t *testing.T) {
	now := time.Now()
	order := port.OrderIssuanceInfo{
		OrderID:    "order-qr-exp",
		EventID:    "event-qr-exp",
		IdentityID: "user-qr-exp",
		ExpiresAt:  now.Add(10 * time.Minute), // han giu ghe, nhu PersistHold ghi
		Items:      []port.OrderIssuanceItem{{TicketTypeID: "type-1", Quantity: 2}},
	}
	issued := []domain.Ticket{
		{ID: "t-1", OrderID: order.OrderID, TicketTypeID: "type-1", JTI: "jti-1", Status: domain.TicketStatusIssued, CreatedAt: now},
		{ID: "t-2", OrderID: order.OrderID, TicketTypeID: "type-1", JTI: "jti-2", Status: domain.TicketStatusIssued, CreatedAt: now},
	}

	cases := map[string]struct {
		status        string
		alreadyIssued bool // IssueTicketsTx bao tien trinh khac vua phat xong
	}{
		"phat moi":               {status: "PAID"},
		"don da ISSUED":          {status: "ISSUED"},
		"thua cuoc dua trong tx": {status: "PAID", alreadyIssued: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			o := order
			o.Status = c.status
			repo := &mockTicketRepo{
				getOrderFn: func(context.Context, string) (port.OrderIssuanceInfo, error) { return o, nil },
				issueTicketsTxFn: func(context.Context, port.OrderIssuanceInfo, []domain.Ticket, string) (bool, error) {
					return c.alreadyIssued, nil
				},
				getTicketsByOrderFn: func(context.Context, string) ([]domain.Ticket, error) { return issued, nil },
			}
			res, err := app.NewIssueTicketsUseCase(repo, testSigner(t), discardLogger()).
				Execute(context.Background(), port.IssueTicketsParams{OrderID: o.OrderID})
			if err != nil {
				t.Fatalf("phat ve: %v", err)
			}
			if len(res.Tickets) != 2 {
				t.Fatalf("so ve = %d, muon 2", len(res.Tickets))
			}

			gate, err := authx.NewQREngine([]byte("super-secret-test-key-32-bytes!"))
			if err != nil {
				t.Fatal(err)
			}
			gate.WithClock(func() time.Time { return now.Add(30 * 24 * time.Hour) })
			for _, tk := range res.Tickets {
				claims, err := gate.Verify(tk.QRPayload)
				if err != nil {
					t.Fatalf("ve %s quet ngay su kien: %v", tk.ID, err)
				}
				if claims.ExpiresAt != 0 {
					t.Fatalf("ve %s co exp = %v, muon 0 (khong gioi han)", tk.ID, time.Unix(claims.ExpiresAt, 0))
				}
			}
		})
	}
}
