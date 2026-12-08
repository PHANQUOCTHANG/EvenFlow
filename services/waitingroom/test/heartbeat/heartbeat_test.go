//go:build integration

// Package heartbeat kiem EVF-58 voi Redis that: tat mang 3 phut van giu rank,
// qua 5 phut + 90s bi danh dau DROPPED va cho phep join lai o cuoi hang.
package heartbeat

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/libs/go/testx"
	redisadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/redis"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testx.Shutdown()
	os.Exit(code)
}

func TestHeartbeatGraceAndDrop_RealRedis(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: testx.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	ctx := context.Background()
	ev := "ev-hb-" + t.Name()

	// Mo ban T0 da qua de join di thang vao QUEUED FIFO.
	rdb.HSet(ctx, "wr:{"+ev+"}:meta", "sale_start_ms", "1")
	q, err := redisadapter.NewQueue(ctx, rdb, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	r1, err := q.Join(ctx, ev, "user-1", "tok-1")
	if err != nil || r1.Rank != 1 {
		t.Fatalf("join 1: %+v err=%v", r1, err)
	}
	r2, err := q.Join(ctx, ev, "user-2", "tok-2")
	if err != nil || r2.Rank != 2 {
		t.Fatalf("join 2: %+v err=%v", r2, err)
	}
	rNoHB, err := q.Join(ctx, ev, "user-nohb", "tok-nohb")
	if err != nil || rNoHB.Rank != 3 {
		t.Fatalf("join 3: %+v err=%v", rNoHB, err)
	}

	t0 := time.Now()
	if _, err := q.HeartbeatAt(ctx, ev, r1.Token, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := q.HeartbeatAt(ctx, ev, r2.Token, t0); err != nil {
		t.Fatal(err)
	}

	// AC-1: Mat mang 3 phut (chua qua 90s + 5m = 390s) -> SweepDropped khong loai bo.
	if dropped, err := q.SweepDroppedAt(ctx, ev, t0.Add(3*time.Minute), 100); err != nil || dropped != 0 {
		t.Fatalf("mat mang 3 phut bi drop som: dropped=%d err=%v", dropped, err)
	}
	pos1, err := q.Status(ctx, ev, r1.Token)
	if err != nil || pos1.State != domain.StateQueued || pos1.Rank != 1 {
		t.Fatalf("rank khong con giu sau 3 phut: %+v err=%v", pos1, err)
	}

	// user-1 heartbeat lai o t0+3m, user-2 khong quay lai va vuot qua 90s + 5m -> DROPPED.
	if _, err := q.HeartbeatAt(ctx, ev, r1.Token, t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	afterExpiry := t0.Add(domain.DefaultDisconnectAfter + domain.DefaultGracePeriod + 2*time.Second)
	dropped, err := q.SweepDroppedAt(ctx, ev, afterExpiry, 100)
	if err != nil || dropped != 1 {
		t.Fatalf("ky vong drop dung 1 phien user-2: dropped=%d err=%v", dropped, err)
	}

	pos2, err := q.Status(ctx, ev, r2.Token)
	if err != nil || pos2.State != domain.StateDropped {
		t.Fatalf("user-2 phai la DROPPED: %+v err=%v", pos2, err)
	}

	// Phien khong dung heartbeat (smoke/k6) khong bi anh huong.
	posNoHB, err := q.Status(ctx, ev, rNoHB.Token)
	if err != nil || posNoHB.State != domain.StateQueued {
		t.Fatalf("phien khong heartbeat bi anh huong: %+v err=%v", posNoHB, err)
	}

	// AC-2: user-2 join lai duoc xep o cuoi hang voi token moi.
	rejoin, err := q.Join(ctx, ev, "user-2", "tok-2-rejoin")
	if err != nil || !rejoin.IsNew || rejoin.Token != "tok-2-rejoin" || rejoin.State != domain.StateQueued {
		t.Fatalf("user-2 join lai that bai: %+v err=%v", rejoin, err)
	}
}
