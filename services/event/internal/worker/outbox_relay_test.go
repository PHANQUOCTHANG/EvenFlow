package worker_test

import (
	"io"
	"log/slog"
	"testing"

	"github.com/eventflow/eventflow/libs/go/mq"
	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/worker"
)

func TestDefaultRoutes_ModerationDiAiDirect(t *testing.T) {
	routes := worker.DefaultRoutes()
	if routes[app.ModerationRoutingKey] != "ai.direct" {
		t.Fatalf("job kiem duyet phai di exchange ai.direct, got %q", routes[app.ModerationRoutingKey])
	}
	if routes[app.ReportRoutingKey] != "ai.direct" {
		t.Fatalf("job bao cao sau ban phai di exchange ai.direct, got %q", routes[app.ReportRoutingKey])
	}
}

// EV-154: event.cancelled phai co tuyen, neu khong relay bo qua dong do moi vong (khong danh
// dau published_at) va payment khong bao gio nhan duoc de hoan tien.
func TestDefaultRoutes_EventCancelledDiEventEvents(t *testing.T) {
	routes := worker.DefaultRoutes()
	if got := routes[app.EventCancelledRoutingKey]; got != mq.EventExchange {
		t.Fatalf("event.cancelled phai di exchange %q, got %q", mq.EventExchange, got)
	}
	if app.EventCancelledRoutingKey != mq.EventCancelledKey {
		t.Fatalf("routing key event-service %q khac binding payment %q", app.EventCancelledRoutingKey, mq.EventCancelledKey)
	}
}

func TestNewOutboxRelay_CauHinhSaiThiLoi(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := worker.DefaultOutboxRelayConfig()
	if _, err := worker.NewOutboxRelay(nil, nil, worker.DefaultRoutes(), cfg, log); err == nil {
		t.Error("thieu db/publisher phai loi luc khoi dong")
	}
	bad := cfg
	bad.Batch = 0
	if _, err := worker.NewOutboxRelay(nil, nil, worker.DefaultRoutes(), bad, log); err == nil {
		t.Error("batch 0 phai loi")
	}
}

func TestDefaultOutboxRelayConfig_ChiLayDongCuaEvent(t *testing.T) {
	cfg := worker.DefaultOutboxRelayConfig()
	if cfg.AggregateType != app.OutboxAggregateEvent {
		t.Fatalf("relay event chi duoc lay aggregate_type %q, got %q", app.OutboxAggregateEvent, cfg.AggregateType)
	}
	if cfg.Interval <= 0 || cfg.Batch <= 0 {
		t.Fatalf("cau hinh mac dinh khong hop le: %+v", cfg)
	}
}
