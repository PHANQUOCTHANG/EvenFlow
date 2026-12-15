package worker_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/eventflow/eventflow/services/payment/internal/worker"
)

// Moi routing key payment ghi vao outbox (adapter/postgres/repository.go) phai nam trong danh
// sach relay, neu khong dong do nam mai trong outbox_events.
func TestDefaultConfig_PhuMoiRoutingKeyCuaPayment(t *testing.T) {
	cfg := worker.DefaultOutboxRelayConfig()
	for _, k := range []string{"order.paid", "hold.released", "payment.refunded"} {
		if !slices.Contains(cfg.RoutingKeys, k) {
			t.Errorf("thieu routing key %q trong %v", k, cfg.RoutingKeys)
		}
	}
	for _, k := range cfg.RoutingKeys {
		if len(k) >= len("ticketing.") && k[:len("ticketing.")] == "ticketing." {
			t.Errorf("relay payment khong duoc lay dong cua ticketing: %q", k)
		}
	}
	if cfg.Batch <= 0 || cfg.Interval <= 0 {
		t.Errorf("cau hinh mac dinh sai: %+v", cfg)
	}
}

func TestOutboxRelay_NilPoolAndCancelledRun(t *testing.T) {
	r := worker.NewOutboxRelay(
		nil,
		nil,
		worker.OutboxRelayConfig{},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	n, err := r.RelayOnce(context.Background())
	if n != 0 || err == nil || !strings.Contains(err.Error(), "pool nil") {
		t.Fatalf("RelayOnce(nil pool) = (%d, %v), want pool nil error", n, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run(cancelled) = %v, want context.Canceled", err)
	}
}
