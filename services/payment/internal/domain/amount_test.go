package domain_test

// EV-200 plan muc 1: ham thuan domain.VerifyPaidAmount(paidCents, orderTotalCents int64) error
// tra ErrAmountMismatch (co the boc them so lieu) khi khac nhau; 0 chi hop le khi tong don cung bang 0.

import (
	"errors"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/domain"
)

func TestEV200_AC1_VerifyPaidAmount(t *testing.T) {
	cases := []struct {
		name        string
		paid, total int64
		wantErr     bool
	}{
		{"equal", 50_000_000, 50_000_000, false},
		{"lower (DEF-EXP-001 amount=1)", 1, 50_000_000, true},
		{"higher", 60_000_000, 50_000_000, true},
		{"missing amount (0) vs positive total (AC-3)", 0, 50_000_000, true},
		{"free order 0 == 0", 0, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := domain.VerifyPaidAmount(c.paid, c.total)
			if c.wantErr != (err != nil) {
				t.Fatalf("paid=%d total=%d: wantErr=%v got %v", c.paid, c.total, c.wantErr, err)
			}
			if c.wantErr && !errors.Is(err, domain.ErrAmountMismatch) {
				t.Errorf("mong errors.Is ErrAmountMismatch, nhan %v", err)
			}
		})
	}
}
