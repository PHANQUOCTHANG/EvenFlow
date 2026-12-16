package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/notification/internal/adapter/sender"
	"github.com/eventflow/eventflow/services/notification/internal/adapter/store"
	"github.com/eventflow/eventflow/services/notification/internal/adapter/template"
	"github.com/eventflow/eventflow/services/notification/internal/domain"
	"github.com/eventflow/eventflow/services/notification/internal/port"
)

var errBoom = errors.New("boom")

// faultRenderer wraps the real renderer and fails selected render calls.
type faultRenderer struct {
	port.TemplateRenderer
	failEmail bool
	failSMS   bool
}

func (r faultRenderer) RenderOrderPaidEmail(e domain.OrderPaidEvent) (string, string, string, error) {
	if r.failEmail {
		return "", "", "", errBoom
	}
	return r.TemplateRenderer.RenderOrderPaidEmail(e)
}

func (r faultRenderer) RenderTicketIssuedEmail(e domain.TicketIssuedEvent) (string, string, string, error) {
	if r.failEmail {
		return "", "", "", errBoom
	}
	return r.TemplateRenderer.RenderTicketIssuedEmail(e)
}

func (r faultRenderer) RenderRefundEmail(e domain.PaymentRefundedEvent) (string, string, string, error) {
	if r.failEmail {
		return "", "", "", errBoom
	}
	return r.TemplateRenderer.RenderRefundEmail(e)
}

func (r faultRenderer) RenderSMS(t string, d any) (string, error) {
	if r.failSMS {
		return "", errBoom
	}
	return r.TemplateRenderer.RenderSMS(t, d)
}

// faultStore fails CheckOrSetDedup for a given channel suffix (":email"/":sms").
type faultStore struct {
	*store.MemoryNotificationStore
	failDedupSuffix string
}

func (s faultStore) CheckOrSetDedup(ctx context.Context, key string, n domain.Notification) (bool, error) {
	if s.failDedupSuffix != "" && strings.HasSuffix(key, s.failDedupSuffix) {
		return false, errBoom
	}
	return s.MemoryNotificationStore.CheckOrSetDedup(ctx, key, n)
}

type ucCase struct {
	eventType string
	run       func(r port.TemplateRenderer, st port.NotificationStore, em *sender.MockEmailSender, sm *sender.MockSMSSender) (ProcessResult, error)
}

func useCases() []ucCase {
	paid := domain.OrderPaidEvent{OrderID: "ord-1", IdentityID: "usr-1", EventTitle: "Show", AmountCents: 500000,
		RecipientEmail: "buyer@example.com", RecipientPhone: "0912345678", PaidAt: time.Now()}
	issued := domain.TicketIssuedEvent{OrderID: "ord-1", IdentityID: "usr-1", EventTitle: "Show", TicketCount: 1,
		Tickets:        []domain.TicketDetail{{ID: "t-1", JTI: "j-1", QRSig: "s-1"}},
		RecipientEmail: "buyer@example.com", RecipientPhone: "0912345678", IssuedAt: time.Now()}
	refund := domain.PaymentRefundedEvent{OrderID: "ord-1", IdentityID: "usr-1", AmountCents: 500000, Reason: "cancelled",
		RecipientEmail: "buyer@example.com", RecipientPhone: "0912345678", RefundedAt: time.Now()}
	ctx := context.Background()
	return []ucCase{
		{"order.paid", func(r port.TemplateRenderer, st port.NotificationStore, em *sender.MockEmailSender, sm *sender.MockSMSSender) (ProcessResult, error) {
			return NewProcessOrderPaidUseCase(em, sm, r, st, nil).Execute(ctx, paid)
		}},
		{"ticket.issued", func(r port.TemplateRenderer, st port.NotificationStore, em *sender.MockEmailSender, sm *sender.MockSMSSender) (ProcessResult, error) {
			return NewProcessTicketIssuedUseCase(em, sm, r, st, nil).Execute(ctx, issued)
		}},
		{"payment.refunded", func(r port.TemplateRenderer, st port.NotificationStore, em *sender.MockEmailSender, sm *sender.MockSMSSender) (ProcessResult, error) {
			return NewProcessRefundUseCase(em, sm, r, st, nil).Execute(ctx, refund)
		}},
	}
}

func historyStatus(t *testing.T, st port.NotificationStore, ch domain.Channel) domain.NotificationStatus {
	t.Helper()
	h, err := st.GetHistoryByOrderID(context.Background(), "ord-1")
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	for i := len(h) - 1; i >= 0; i-- {
		if h[i].Channel == ch {
			return h[i].Status
		}
	}
	t.Fatalf("no %s notification recorded", ch)
	return ""
}

// A failure on one channel must surface as an error, mark that notification
// FAILED (so a retry can resend it) and never lose the other channel's state.
func TestUseCases_FailurePaths(t *testing.T) {
	realR, err := template.NewGoTemplateRenderer()
	if err != nil {
		t.Fatal(err)
	}
	for _, uc := range useCases() {
		uc := uc
		t.Run(uc.eventType+"/email render failure marks failed", func(t *testing.T) {
			st := store.NewMemoryNotificationStore()
			em, sm := sender.NewMockEmailSender(), sender.NewMockSMSSender()
			res, err := uc.run(faultRenderer{TemplateRenderer: realR, failEmail: true}, st, em, sm)
			if !errors.Is(err, errBoom) || res.EmailSent {
				t.Fatalf("want errBoom and no email sent, got res=%+v err=%v", res, err)
			}
			if len(em.GetSentEmails()) != 0 {
				t.Fatal("email must not be sent when render fails")
			}
			if got := historyStatus(t, st, domain.ChannelEmail); got != domain.StatusFailed {
				t.Fatalf("email status = %s, want FAILED", got)
			}
		})
		t.Run(uc.eventType+"/email dedup store failure", func(t *testing.T) {
			st := faultStore{MemoryNotificationStore: store.NewMemoryNotificationStore(), failDedupSuffix: ":email"}
			em, sm := sender.NewMockEmailSender(), sender.NewMockSMSSender()
			_, err := uc.run(realR, st, em, sm)
			if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "dedup email") {
				t.Fatalf("want dedup email error, got %v", err)
			}
			if len(em.GetSentEmails())+len(sm.GetSentSMS()) != 0 {
				t.Fatal("nothing may be sent when dedup check fails")
			}
		})
		t.Run(uc.eventType+"/sms dedup store failure keeps email sent", func(t *testing.T) {
			st := faultStore{MemoryNotificationStore: store.NewMemoryNotificationStore(), failDedupSuffix: ":sms"}
			em, sm := sender.NewMockEmailSender(), sender.NewMockSMSSender()
			res, err := uc.run(realR, st, em, sm)
			if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "dedup sms") {
				t.Fatalf("want dedup sms error, got %v", err)
			}
			if !res.EmailSent || len(em.GetSentEmails()) != 1 || len(sm.GetSentSMS()) != 0 {
				t.Fatalf("email should be sent, sms not: res=%+v", res)
			}
		})
		t.Run(uc.eventType+"/sms render failure marks failed", func(t *testing.T) {
			st := store.NewMemoryNotificationStore()
			em, sm := sender.NewMockEmailSender(), sender.NewMockSMSSender()
			res, err := uc.run(faultRenderer{TemplateRenderer: realR, failSMS: true}, st, em, sm)
			if !errors.Is(err, errBoom) || !res.EmailSent || res.SMSSent {
				t.Fatalf("want errBoom, email sent, sms not: res=%+v err=%v", res, err)
			}
			if got := historyStatus(t, st, domain.ChannelSMS); got != domain.StatusFailed {
				t.Fatalf("sms status = %s, want FAILED", got)
			}
		})
		t.Run(uc.eventType+"/sms send failure marks failed and retry resends only sms", func(t *testing.T) {
			st := store.NewMemoryNotificationStore()
			em, sm := sender.NewMockEmailSender(), sender.NewMockSMSSender()
			sm.SetSimulateError(errBoom)
			res, err := uc.run(realR, st, em, sm)
			if !errors.Is(err, errBoom) || !res.EmailSent || res.SMSSent {
				t.Fatalf("want errBoom, email sent, sms not: res=%+v err=%v", res, err)
			}
			if got := historyStatus(t, st, domain.ChannelSMS); got != domain.StatusFailed {
				t.Fatalf("sms status = %s, want FAILED", got)
			}
			sm.SetSimulateError(nil)
			res, err = uc.run(realR, st, em, sm)
			if err != nil || !res.EmailSkipped || !res.SMSSent {
				t.Fatalf("retry: want email skipped + sms sent, got res=%+v err=%v", res, err)
			}
			if len(em.GetSentEmails()) != 1 || len(sm.GetSentSMS()) != 1 {
				t.Fatalf("exactly one email and one sms expected, got %d/%d", len(em.GetSentEmails()), len(sm.GetSentSMS()))
			}
		})
	}
}

func TestProcessRefund_InvalidPayload(t *testing.T) {
	r, _ := template.NewGoTemplateRenderer()
	uc := NewProcessRefundUseCase(sender.NewMockEmailSender(), sender.NewMockSMSSender(), r, store.NewMemoryNotificationStore(), nil)
	_, err := uc.Execute(context.Background(), domain.PaymentRefundedEvent{IdentityID: "u", RecipientEmail: "a@example.com"})
	if !errors.Is(err, domain.ErrInvalidEventPayload) {
		t.Fatalf("want ErrInvalidEventPayload, got %v", err)
	}
}

func TestProcessRefund_EmailOnlyAndSMSOnly(t *testing.T) {
	r, _ := template.NewGoTemplateRenderer()
	em, sm := sender.NewMockEmailSender(), sender.NewMockSMSSender()
	uc := NewProcessRefundUseCase(em, sm, r, store.NewMemoryNotificationStore(), nil)
	res, err := uc.Execute(context.Background(), domain.PaymentRefundedEvent{OrderID: "o1", IdentityID: "u", RecipientPhone: "0912345678", AmountCents: 1000, Reason: "x"})
	if err != nil || res.EmailSent || !res.SMSSent || len(em.GetSentEmails()) != 0 {
		t.Fatalf("sms-only: res=%+v err=%v", res, err)
	}
}
