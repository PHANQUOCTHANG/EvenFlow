package domain

import (
	"testing"
	"time"
)

func TestEvaluateConnection_EVF58(t *testing.T) {
	t0 := int64(1_700_000_000_000)
	disc := DefaultDisconnectAfter.Milliseconds()
	grace := DefaultGracePeriod.Milliseconds()

	t.Run("trong 90s van la ACTIVE va giu rank", func(t *testing.T) {
		got := EvaluateConnection(t0, disc, grace, t0+60_000)
		if got.Disconnected || got.State != StateQueued {
			t.Fatalf("unexpected state: %+v", got)
		}
	})

	t.Run("mat mang 3 phut (>90s nhung <5m+90s) van giu cho trong grace", func(t *testing.T) {
		got := EvaluateConnection(t0, disc, grace, t0+(3*time.Minute).Milliseconds())
		if !got.Disconnected || got.State != StateQueued || got.RemainingGraceMs <= 0 {
			t.Fatalf("expected GRACE_HELD queued, got %+v", got)
		}
	})

	t.Run("qua 5 phut + 90s bi danh dau DROPPED", func(t *testing.T) {
		got := EvaluateConnection(t0, disc, grace, t0+disc+grace+1_000)
		if got.State != StateDropped || got.RemainingGraceMs != 0 {
			t.Fatalf("expected StateDropped, got %+v", got)
		}
		if PollInterval(StateDropped, -1) != pollFar {
			t.Fatalf("StateDropped poll interval mismatch")
		}
	})
}
