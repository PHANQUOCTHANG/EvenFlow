package domain_test

// Test minh hoa cho buoi trinh bay: tao PR de GitHub Actions tu chay unit test.
// Nhip poll lay tu luat BR-Q4: gan luot 3 giay, trung binh 10 giay, xa luot 30 giay.

import (
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

func TestDemoCI_PollInterval_QueuedBoundaries(t *testing.T) {
	cases := []struct {
		rank int64
		want time.Duration
	}{
		{1, 3 * time.Second},      // gan luot
		{499, 3 * time.Second},    // bien duoi 500
		{500, 10 * time.Second},   // bien 500
		{9999, 10 * time.Second},  // bien duoi 10000
		{10000, 30 * time.Second}, // xa luot
	}
	for _, c := range cases {
		if got := domain.PollInterval(domain.StateQueued, c.rank); got != c.want {
			t.Fatalf("PollInterval(QUEUED, %d) = %v, muon %v (BR-Q4)", c.rank, got, c.want)
		}
	}
}
