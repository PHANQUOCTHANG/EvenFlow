//go:build integration

package worker_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/mq"
	"github.com/eventflow/eventflow/libs/go/testx"
	"github.com/eventflow/eventflow/services/event/internal/worker"
)

type recordedPublish struct {
	exchange, key string
	msg           mq.Message
}

// scriptedPublisher tra loi theo kich ban: lan thu i loi neu failAt[i].
type scriptedPublisher struct {
	mu     sync.Mutex
	calls  []recordedPublish
	failAt map[int]bool
}

func (p *scriptedPublisher) Publish(_ context.Context, exchange, key string, msg mq.Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, recordedPublish{exchange, key, msg})
	if p.failAt[len(p.calls)-1] {
		return errors.New("broker khong xac nhan")
	}
	return nil
}

func (p *scriptedPublisher) snapshot() []recordedPublish {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]recordedPublish(nil), p.calls...)
}

func freshDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", testx.Postgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec("DELETE FROM outbox_events"); err != nil {
		t.Fatal(err)
	}
	return db
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("het gio cho %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Phat that bai thi dung o dong do de giu thu tu: dong truoc da commit, dong loi va dong sau
// van chua phat, va chu ky sau thu lai dung dong loi truoc.
func TestTichHop_Relay_PhatLoiGiuThuTuVaThuLai(t *testing.T) {
	db := freshDB(t)
	first := insertRow(t, db, "event", "moderation")
	second := insertRow(t, db, "event", "moderation")
	third := insertRow(t, db, "event", "report")

	pub := &scriptedPublisher{failAt: map[int]bool{1: true}} // lan phat thu hai loi
	var logs bytes.Buffer
	relay, err := worker.NewOutboxRelay(db, pub, worker.DefaultRoutes(),
		worker.OutboxRelayConfig{Interval: 15 * time.Millisecond, Batch: 10}, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = relay.Run(ctx) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "ca ba dong duoc phat", func() bool {
		return publishedAt(t, db, first) != nil && publishedAt(t, db, second) != nil && publishedAt(t, db, third) != nil
	})

	calls := pub.snapshot()
	if len(calls) != 4 {
		t.Fatalf("muon 4 lan goi Publish (1 ok, 1 loi, 2 thu lai), nhan %d", len(calls))
	}
	order := []string{calls[0].msg.MessageID, calls[1].msg.MessageID, calls[2].msg.MessageID, calls[3].msg.MessageID}
	want := []string{itoa(first), itoa(second), itoa(second), itoa(third)}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("thu tu phat = %v, muon %v", order, want)
		}
	}
	for _, c := range calls {
		if c.exchange != "ai.direct" || c.msg.ContentType != "application/json" || c.msg.Timestamp.IsZero() {
			t.Fatalf("message phat sai: %+v", c)
		}
	}
	if calls[3].key != "report" {
		t.Fatalf("dong thu ba phai di key report, nhan %q", calls[3].key)
	}
	if !strings.Contains(logs.String(), "phat outbox that bai") {
		t.Fatalf("phat loi phai duoc log canh bao: %s", logs.String())
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// trace_id cua dong outbox di theo message thanh CorrelationID de truy vet xuyen dich vu.
func TestTichHop_Relay_TraceIDThanhCorrelationID(t *testing.T) {
	db := freshDB(t)
	withTrace := insertRow(t, db, "event", "moderation")
	noTrace := insertRow(t, db, "event", "moderation")
	if _, err := db.Exec(`UPDATE outbox_events SET trace_id = 'trace-abc' WHERE id = $1`, withTrace); err != nil {
		t.Fatal(err)
	}

	pub := &scriptedPublisher{}
	relay, err := worker.NewOutboxRelay(db, pub, worker.DefaultRoutes(),
		worker.OutboxRelayConfig{Interval: 15 * time.Millisecond, Batch: 10}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = relay.Run(ctx) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "ca hai dong duoc phat", func() bool {
		return publishedAt(t, db, withTrace) != nil && publishedAt(t, db, noTrace) != nil
	})
	byID := map[string]mq.Message{}
	for _, c := range pub.snapshot() {
		byID[c.msg.MessageID] = c.msg
	}
	if got := byID[itoa(withTrace)].CorrelationID; got != "trace-abc" {
		t.Fatalf("CorrelationID = %q, muon trace-abc", got)
	}
	if got := byID[itoa(noTrace)].CorrelationID; got != "" {
		t.Fatalf("khong co trace_id thi CorrelationID phai rong, nhan %q", got)
	}
}

// DB hong thi Run log loi moi chu ky nhung khong thoat; chi thoat khi ctx bi huy.
func TestTichHop_Relay_DBHongKhongLamDungVongLap(t *testing.T) {
	db, err := sql.Open("postgres", testx.Postgres(t))
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	var mu sync.Mutex
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(lockedWriter{&mu, &logs}, nil))
	relay, err := worker.NewOutboxRelay(db, &scriptedPublisher{}, worker.DefaultRoutes(),
		worker.OutboxRelayConfig{Interval: 10 * time.Millisecond, Batch: 5}, log)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- relay.Run(ctx) }()

	waitFor(t, "log loi vong relay", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Count(logs.String(), "vong relay outbox that bai") >= 2
	})
	select {
	case err := <-done:
		t.Fatalf("Run khong duoc thoat khi DB hong: %v", err)
	default:
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run = %v, muon context.Canceled", err)
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	b  *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}
