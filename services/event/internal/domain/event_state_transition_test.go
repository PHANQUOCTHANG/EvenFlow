package domain_test

// Kiem thu chuyen trang thai (state transition testing) cho vong doi su kien.
//
// Bang chuyen trang thai day du: 9 trang thai x 9 su kien = 81 o. O hop le (19 o) phai
// chuyen dung trang thai dich; o khong hop le (62 o, dau "-" trong bang) phai tra
// ErrInvalidStateTransition va GIU NGUYEN trang thai. Phu ca 0-switch (moi chuyen tiep hop le
// mot lan) va toan bo chuyen tiep khong hop le (ca am).
//
// Nguon ky vong: docs/01-nghiep-vu.md muc 2.1 (DRAFT -> PENDING_REVIEW -> SCHEDULED|REJECTED,
// SCHEDULED -> ON_SALE tai T0, ON_SALE -> SOLD_OUT|CLOSED -> COMPLETED, huy truoc khi hoan tat)
// va BR-E5 (Moderator lat nguoc REJECTED). Nhung cho dac ta khong noi ro (nop lai tu REJECTED,
// SOLD_OUT -> CLOSED) lay theo dac ta chi tiet EV-118/EV-121 ghi trong chu thich cua domain.

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
)

func TestEventLifecycle_StateTransitionTable(t *testing.T) {
	now := time.Now().UTC()
	t0 := now.Add(2 * time.Hour) // du xa de qua guard BR-E2 (>= 30 phut)

	states := []domain.EventStatus{
		domain.StatusDraft, domain.StatusPendingReview, domain.StatusScheduled,
		domain.StatusOnSale, domain.StatusSoldOut, domain.StatusClosed,
		domain.StatusCompleted, domain.StatusRejected, domain.StatusCancelled,
	}
	events := []struct {
		name string
		fire func(e *domain.Event) error
	}{
		{"Submit", func(e *domain.Event) error { return e.SubmitForReview() }},
		{"Approve", func(e *domain.Event) error { return e.Approve(now) }},
		{"ApproveOverride", func(e *domain.Event) error { return e.ApproveOverride(now) }},
		{"Reject", func(e *domain.Event) error { return e.Reject() }},
		{"OpenSale", func(e *domain.Event) error { return e.OpenSale(t0.Add(time.Minute)) }},
		{"MarkSoldOut", func(e *domain.Event) error { return e.MarkSoldOut() }},
		{"CloseSale", func(e *domain.Event) error { return e.CloseSale() }},
		{"Complete", func(e *domain.Event) error { return e.Complete() }},
		{"Cancel", func(e *domain.Event) error { return e.Cancel() }},
	}

	// Bang ky vong: [trang thai][su kien] = trang thai dich; khong co trong map = khong hop le.
	valid := map[domain.EventStatus]map[string]domain.EventStatus{
		domain.StatusDraft:         {"Submit": domain.StatusPendingReview, "Cancel": domain.StatusCancelled},
		domain.StatusPendingReview: {"Approve": domain.StatusScheduled, "ApproveOverride": domain.StatusScheduled, "Reject": domain.StatusRejected, "Cancel": domain.StatusCancelled},
		domain.StatusScheduled:     {"OpenSale": domain.StatusOnSale, "Cancel": domain.StatusCancelled},
		domain.StatusOnSale:        {"MarkSoldOut": domain.StatusSoldOut, "CloseSale": domain.StatusClosed, "Cancel": domain.StatusCancelled},
		domain.StatusSoldOut:       {"CloseSale": domain.StatusClosed, "Complete": domain.StatusCompleted, "Cancel": domain.StatusCancelled},
		domain.StatusClosed:        {"Complete": domain.StatusCompleted, "Cancel": domain.StatusCancelled},
		domain.StatusCompleted:     {},
		domain.StatusRejected:      {"Submit": domain.StatusPendingReview, "ApproveOverride": domain.StatusScheduled, "Cancel": domain.StatusCancelled},
		domain.StatusCancelled:     {},
	}

	soHopLe, soKhongHopLe := 0, 0
	for _, s := range states {
		for _, ev := range events {
			want, ok := valid[s][ev.name]
			t.Run(fmt.Sprintf("%s_%s", s, ev.name), func(t *testing.T) {
				e := &domain.Event{
					Status:      s,
					SaleStartAt: t0,
					Tiers:       []domain.TicketTier{{Quota: 100, PriceCents: 0}},
				}
				err := ev.fire(e)
				if ok {
					if err != nil || e.Status != want {
						t.Fatalf("%s --%s--> muon %s, nhan status=%s err=%v", s, ev.name, want, e.Status, err)
					}
					return
				}
				if !errors.Is(err, domain.ErrInvalidStateTransition) || e.Status != s {
					t.Fatalf("%s --%s--> phai bi tu choi va giu nguyen trang thai, nhan status=%s err=%v", s, ev.name, e.Status, err)
				}
			})
			if ok {
				soHopLe++
			} else {
				soKhongHopLe++
			}
		}
	}
	if soHopLe != 19 || soKhongHopLe != 62 {
		t.Fatalf("bang chuyen trang thai phai co 19 o hop le va 62 o khong hop le, dang co %d va %d", soHopLe, soKhongHopLe)
	}
}

// Guard tren cac chuyen tiep hop le: dung trang thai nguon nhung dieu kien khong thoa thi bi chan.
func TestEventLifecycle_Guards(t *testing.T) {
	now := time.Now().UTC()

	// BR-E1: nop duyet khi chua co hang ve hop le -> ErrNoValidTicketTiers.
	e := &domain.Event{Status: domain.StatusDraft, SaleStartAt: now.Add(2 * time.Hour)}
	if err := e.SubmitForReview(); !errors.Is(err, domain.ErrNoValidTicketTiers) || e.Status != domain.StatusDraft {
		t.Fatalf("BR-E1: muon ErrNoValidTicketTiers, nhan %v (status %s)", err, e.Status)
	}

	// BR-E2 (bien): T0 cach thoi diem duyet 29 phut -> tu choi; 30 phut -> cho phep.
	lead := domain.MinSaleLead()
	e = &domain.Event{Status: domain.StatusPendingReview, SaleStartAt: now.Add(lead - time.Minute)}
	if err := e.Approve(now); !errors.Is(err, domain.ErrSaleStartTimeTooEarly) {
		t.Fatalf("BR-E2 duoi bien: muon ErrSaleStartTimeTooEarly, nhan %v", err)
	}
	e = &domain.Event{Status: domain.StatusPendingReview, SaleStartAt: now.Add(lead)}
	if err := e.Approve(now); err != nil || e.Status != domain.StatusScheduled {
		t.Fatalf("BR-E2 dung bien: muon SCHEDULED, nhan %v (status %s)", err, e.Status)
	}

	// Mo ban truoc T0 -> bi chan, van SCHEDULED.
	t0 := now.Add(time.Hour)
	e = &domain.Event{Status: domain.StatusScheduled, SaleStartAt: t0}
	if err := e.OpenSale(t0.Add(-time.Second)); !errors.Is(err, domain.ErrInvalidStateTransition) || e.Status != domain.StatusScheduled {
		t.Fatalf("mo ban truoc T0 phai bi chan, nhan %v (status %s)", err, e.Status)
	}
}

// Kiem thu vong lap (loop testing) cho vong lap duyet hang ve trong SubmitForReview (BR-E1):
// so lan lap 0, 1, 2, m va n (rat nhieu), ket hop vi tri hang ve hop le dau / cuoi / khong co.
func TestSubmitForReview_LoopTesting(t *testing.T) {
	hopLe := domain.TicketTier{Quota: 10, PriceCents: 100_000}
	hetQuota := domain.TicketTier{Quota: 0, PriceCents: 100_000}
	nhieu := func(n int, last domain.TicketTier) []domain.TicketTier {
		ts := make([]domain.TicketTier, n)
		for i := range ts {
			ts[i] = hetQuota
		}
		ts[n-1] = last
		return ts
	}
	cases := []struct {
		name  string
		tiers []domain.TicketTier
		ok    bool
	}{
		{"0 lan lap: khong co hang ve", nil, false},
		{"1 lan lap: 1 hang ve hop le", []domain.TicketTier{hopLe}, true},
		{"1 lan lap: 1 hang ve quota 0", []domain.TicketTier{hetQuota}, false},
		{"2 lan lap: hang ve hop le o cuoi", []domain.TicketTier{hetQuota, hopLe}, true},
		{"m = 5 lan lap: khong hang nao hop le", nhieu(5, hetQuota), false},
		{"n = 1000 lan lap: hang hop le o cuoi", nhieu(1000, hopLe), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := &domain.Event{Status: domain.StatusDraft, Tiers: c.tiers}
			err := e.SubmitForReview()
			if c.ok && (err != nil || e.Status != domain.StatusPendingReview) {
				t.Fatalf("muon PENDING_REVIEW, nhan %v (status %s)", err, e.Status)
			}
			if !c.ok && !errors.Is(err, domain.ErrNoValidTicketTiers) {
				t.Fatalf("muon ErrNoValidTicketTiers, nhan %v", err)
			}
		})
	}
}
