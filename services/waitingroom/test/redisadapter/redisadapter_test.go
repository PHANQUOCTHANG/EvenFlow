//go:build integration

// Package redisadapter_test (EV-205) kiem cac thao tac Queue / FencedQueue / OpsReader tren Redis that qua chinh cac
// script Lua production: fencing leader_epoch (BR-Q5.1), ghi de admit rate, sold-out (BR-Q6), heartbeat (EVF-58),
// va cach adapter xu ly loi ha tang (Redis chet).
package redisadapter_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/libs/go/loadsignal"
	"github.com/eventflow/eventflow/libs/go/testx"
	redisadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/redis"
	"github.com/eventflow/eventflow/services/waitingroom/internal/app"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testx.Shutdown()
	os.Exit(code)
}

type env struct {
	q   *redisadapter.Queue
	rdb *redis.Client
	ev  string
	ctx context.Context
}

func setup(t *testing.T) *env {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: testx.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	q, err := redisadapter.NewQueue(context.Background(), rdb, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ev := fmt.Sprintf("ra-%s-%d", strings.ReplaceAll(t.Name(), "/", "-"), time.Now().UnixNano())
	return &env{q: q, rdb: rdb, ev: ev, ctx: context.Background()}
}

func (e *env) key(suffix string) string { return "wr:{" + e.ev + "}:" + suffix }

func (e *env) afterT0(t *testing.T) {
	t.Helper()
	if err := e.rdb.HSet(e.ctx, e.key("meta"), "sale_start_ms", 1).Err(); err != nil {
		t.Fatal(err)
	}
}

func (e *env) setEpoch(t *testing.T, n int64) {
	t.Helper()
	if err := e.rdb.Set(e.ctx, e.key("leader_epoch"), n, 0).Err(); err != nil {
		t.Fatal(err)
	}
}

func (e *env) join(t *testing.T, i int) redisadapter.JoinResult {
	t.Helper()
	res, err := e.q.Join(e.ctx, e.ev, fmt.Sprintf("id-%03d", i), fmt.Sprintf("tok-%03d", i))
	if err != nil {
		t.Fatalf("join %d: %v", i, err)
	}
	return res
}

// ---------- QueueDepth / SaleStart / RoomConfigured / MarkSoldOut ----------

func TestQueueDepth_CountsWaitingAndFencedSeesSame(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	if n, err := e.q.QueueDepth(e.ctx, e.ev); err != nil || n != 0 {
		t.Fatalf("hang rong: n=%d err=%v", n, err)
	}
	for i := 1; i <= 3; i++ {
		e.join(t, i)
	}
	e.join(t, 2) // BR-Q3: join lai idempotent, khong tang do sau hang
	if n, err := e.q.QueueDepth(e.ctx, e.ev); err != nil || n != 3 {
		t.Fatalf("QueueDepth = %d err=%v, mong 3", n, err)
	}
	if n, err := e.q.Fenced(1).QueueDepth(e.ctx, e.ev); err != nil || n != 3 {
		t.Fatalf("Fenced.QueueDepth = %d err=%v, mong 3", n, err)
	}
}

func TestSaleStart_And_RoomConfigured(t *testing.T) {
	e := setup(t)
	if _, ok, err := e.q.SaleStart(e.ctx, e.ev); err != nil || ok {
		t.Fatalf("chua cau hinh: ok=%v err=%v, mong ok=false (khong duoc coi la da qua T0)", ok, err)
	}
	if ok, err := e.q.RoomConfigured(e.ctx, e.ev); err != nil || ok {
		t.Fatalf("RoomConfigured truoc: ok=%v err=%v", ok, err)
	}
	want := time.Now().Add(time.Hour).Truncate(time.Millisecond)
	if err := e.rdb.HSet(e.ctx, e.key("meta"), "sale_start_ms", want.UnixMilli()).Err(); err != nil {
		t.Fatal(err)
	}
	got, ok, err := e.q.SaleStart(e.ctx, e.ev)
	if err != nil || !ok || !got.Equal(want) {
		t.Fatalf("SaleStart = %v ok=%v err=%v, mong %v", got, ok, err, want)
	}
	if ok, err := e.q.RoomConfigured(e.ctx, e.ev); err != nil || !ok {
		t.Fatalf("RoomConfigured sau: ok=%v err=%v", ok, err)
	}
}

func TestMarkSoldOut_VisibleToOps(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	ops := redisadapter.NewOpsReader(e.rdb, nil)
	st, err := ops.QueueOpsState(e.ctx, e.ev, time.Now())
	if err != nil || st.SoldOut {
		t.Fatalf("truoc: %+v err=%v", st, err)
	}
	if err := e.q.MarkSoldOut(e.ctx, e.ev); err != nil {
		t.Fatal(err)
	}
	if st, err = ops.QueueOpsState(e.ctx, e.ev, time.Now()); err != nil || !st.SoldOut {
		t.Fatalf("sau: %+v err=%v, mong SoldOut", st, err)
	}
}

// ---------- Heartbeat ----------

func TestHeartbeat_RenewsGraceDeadline_AndKeepsRank(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	e.join(t, 1)
	second := e.join(t, 2)

	before := time.Now()
	hb, err := e.q.Heartbeat(e.ctx, e.ev, second.Token)
	if err != nil {
		t.Fatal(err)
	}
	if hb.State != domain.StateQueued || hb.Rank != 2 {
		t.Errorf("heartbeat = %+v, mong QUEUED rank 2", hb)
	}
	lo := before.Add(domain.DefaultDisconnectAfter + domain.DefaultGracePeriod).UnixMilli()
	if hb.GraceDeadlineMs < lo || hb.GraceDeadlineMs > lo+10_000 {
		t.Errorf("GraceDeadlineMs = %d, mong ~%d (90s + 5 phut)", hb.GraceDeadlineMs, lo)
	}
}

// ---------- AdmitRate / RateOverride ----------

func TestAdmitRate_RoundTripAndAbsent(t *testing.T) {
	e := setup(t)
	e.setEpoch(t, 1)
	f := e.q.Fenced(1)
	if _, ok, err := f.AdmitRate(e.ctx, e.ev); err != nil || ok {
		t.Fatalf("chua co nhip: ok=%v err=%v", ok, err)
	}
	if err := f.SetAdmitRate(e.ctx, e.ev, 7.5); err != nil {
		t.Fatal(err)
	}
	rate, ok, err := f.AdmitRate(e.ctx, e.ev)
	if err != nil || !ok || rate != 7.5 {
		t.Fatalf("AdmitRate = %v ok=%v err=%v, mong 7.5 (leader moi tiep tuc nhip cu)", rate, ok, err)
	}
}

func TestRateOverride_SetReadClear_BothViews(t *testing.T) {
	e := setup(t)
	f := e.q.Fenced(1)
	if _, active, err := e.q.RateOverride(e.ctx, e.ev); err != nil || active {
		t.Fatalf("Queue.RateOverride ban dau: active=%v err=%v", active, err)
	}
	if _, active, err := f.RateOverride(e.ctx, e.ev); err != nil || active {
		t.Fatalf("Fenced.RateOverride ban dau: active=%v err=%v", active, err)
	}
	if err := e.q.SetRateOverride(e.ctx, e.ev, 3.25); err != nil {
		t.Fatal(err)
	}
	if r, active, err := e.q.RateOverride(e.ctx, e.ev); err != nil || !active || r != 3.25 {
		t.Errorf("Queue.RateOverride = %v active=%v err=%v", r, active, err)
	}
	if r, active, err := f.RateOverride(e.ctx, e.ev); err != nil || !active || r != 3.25 {
		t.Errorf("Fenced.RateOverride = %v active=%v err=%v", r, active, err)
	}
	// Tam dung khan cap = override voi nhip 0 van la active.
	if err := e.q.SetRateOverride(e.ctx, e.ev, 0); err != nil {
		t.Fatal(err)
	}
	if r, active, err := f.RateOverride(e.ctx, e.ev); err != nil || !active || r != 0 {
		t.Errorf("pause: r=%v active=%v err=%v, mong active voi 0", r, active, err)
	}
	if err := e.q.ClearRateOverride(e.ctx, e.ev); err != nil {
		t.Fatal(err)
	}
	if _, active, err := f.RateOverride(e.ctx, e.ev); err != nil || active {
		t.Errorf("sau clear: active=%v err=%v", active, err)
	}
	if _, active, err := e.q.RateOverride(e.ctx, e.ev); err != nil || active {
		t.Errorf("Queue sau clear: active=%v err=%v", active, err)
	}
}

// ---------- Fencing (BR-Q5.1) ----------

// Leader cu (epoch 1) bi tu choi moi lenh ghi khi leader moi (epoch 2) da len; khong lenh nao doi trang thai.
func TestFencing_StaleLeaderIsRejectedOnEveryWrite(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	for i := 1; i <= 3; i++ {
		e.join(t, i)
	}
	e.setEpoch(t, 2)
	stale := e.q.Fenced(1)

	if _, err := stale.Admit(e.ctx, e.ev, 2, time.Minute); !errors.Is(err, domain.ErrFenced) {
		t.Errorf("Admit: mong ErrFenced, nhan %v", err)
	}
	if _, err := stale.Shuffle(e.ctx, e.ev, 42); !errors.Is(err, domain.ErrFenced) {
		t.Errorf("Shuffle: mong ErrFenced, nhan %v", err)
	}
	if err := stale.SetAdmitRate(e.ctx, e.ev, 9); !errors.Is(err, domain.ErrFenced) {
		t.Errorf("SetAdmitRate: mong ErrFenced, nhan %v", err)
	}
	if _, err := stale.SweepDropped(e.ctx, e.ev, 10); !errors.Is(err, domain.ErrFenced) {
		t.Errorf("SweepDropped: mong ErrFenced, nhan %v", err)
	}

	if n := e.rdb.ZCard(e.ctx, e.key("admitted")).Val(); n != 0 {
		t.Errorf("leader cu da tha %d nguoi", n)
	}
	if n := e.rdb.ZCard(e.ctx, e.key("queue")).Val(); n != 3 {
		t.Errorf("hang cho bi doi: %d", n)
	}
	if _, ok, _ := e.q.Fenced(2).AdmitRate(e.ctx, e.ev); ok {
		t.Error("leader cu da ghi de admit_rate")
	}

	// Leader hien tai (epoch 2) thi ghi duoc.
	cur := e.q.Fenced(2)
	got, err := cur.Admit(e.ctx, e.ev, 2, time.Minute)
	if err != nil || len(got) != 2 {
		t.Fatalf("leader hien tai Admit = %v err=%v", got, err)
	}
	if n, err := cur.SweepDropped(e.ctx, e.ev, 0); err != nil || n != 0 {
		t.Errorf("SweepDropped(limit<=0 dung mac dinh) = %d err=%v", n, err)
	}
}

// ---------- OpsReader ----------

func TestOpsReader_NotConfigured(t *testing.T) {
	e := setup(t)
	_, err := redisadapter.NewOpsReader(e.rdb, nil).QueueOpsState(e.ctx, e.ev, time.Now())
	if !errors.Is(err, app.ErrRoomNotConfigured) {
		t.Fatalf("mong ErrRoomNotConfigured, nhan %v", err)
	}
}

func TestOpsReader_SnapshotWithOverrideLeaderAndNoCheckout(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	e.setEpoch(t, 4)
	if err := e.rdb.Set(e.ctx, e.key("leader"), "pod-1", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	e.join(t, 1)
	if err := e.q.Fenced(4).SetAdmitRate(e.ctx, e.ev, 12); err != nil {
		t.Fatal(err)
	}
	if err := e.q.SetRateOverride(e.ctx, e.ev, 2.5); err != nil {
		t.Fatal(err)
	}
	st, err := redisadapter.NewOpsReader(e.rdb, nil).QueueOpsState(e.ctx, e.ev, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if st.Queued != 1 || st.AdmitRatePerSec != 12 || !st.Override.Active || st.Override.RatePerSec == nil || *st.Override.RatePerSec != 2.5 {
		t.Errorf("state = %+v", st)
	}
	if !st.Controller.LeaderPresent || st.Controller.Epoch != 4 {
		t.Errorf("controller = %+v, mong leader co mat, epoch 4", st.Controller)
	}
	if st.Checkout.Signal != app.CheckoutSignalNone {
		t.Errorf("checkout = %+v, mong none khi khong co reader", st.Checkout)
	}
}

// Chua co leader/epoch => Controller rong (khong nham la leader dang chay).
func TestOpsReader_NoLeader(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	st, err := redisadapter.NewOpsReader(e.rdb, nil).QueueOpsState(e.ctx, e.ev, time.Now())
	if err != nil || st.Controller.LeaderPresent || st.Controller.Epoch != 0 || st.Override.Active || st.SoldOut || st.StockZero {
		t.Fatalf("st=%+v err=%v", st, err)
	}
}

func TestLoadSignalCheckout_NoSignal_OK_Error(t *testing.T) {
	e := setup(t)
	key := "ls-" + e.ev

	none := redisadapter.NewLoadSignalCheckout(loadsignal.NewReader(e.rdb, key, 3*time.Second))
	if got := none.Checkout(e.ctx); got.Signal != app.CheckoutSignalNone || got.P99Ms != nil {
		t.Fatalf("khong co pod: %+v, mong none", got)
	}

	snap, _ := json.Marshal(loadsignal.Snapshot{Pod: "p1", AtMs: time.Now().UnixMilli(), Requests: 100, Errors: 5, P99Ms: 250, PoolUsage: 0.4})
	if err := e.rdb.HSet(e.ctx, key, "p1", string(snap)).Err(); err != nil {
		t.Fatal(err)
	}
	got := none.Checkout(e.ctx)
	if got.Signal != app.CheckoutSignalOK || got.Pods != 1 || got.P99Ms == nil || *got.P99Ms != 250 ||
		got.ErrorRate == nil || *got.ErrorRate != 0.05 || got.DBPoolUsage == nil || *got.DBPoolUsage != 0.4 {
		t.Fatalf("checkout ok sai: %+v", got)
	}

	// Ops reader gan checkout vao snapshot.
	e.afterT0(t)
	st, err := redisadapter.NewOpsReader(e.rdb, none).QueueOpsState(e.ctx, e.ev, time.Now())
	if err != nil || st.Checkout.Signal != app.CheckoutSignalOK || st.Checkout.Pods != 1 {
		t.Errorf("ops checkout = %+v err=%v", st.Checkout, err)
	}

	dead := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	defer func() { _ = dead.Close() }()
	if got := redisadapter.NewLoadSignalCheckout(loadsignal.NewReader(dead, key, time.Second)).Checkout(e.ctx); got.Signal != app.CheckoutSignalError {
		t.Errorf("Redis loi: %+v, mong error", got)
	}
}

// ---------- Redis chet: moi thao tac tra loi thay vi nuot ----------

func TestQueue_RedisDown_AllOperationsError(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: testx.Redis(t)})
	q, err := redisadapter.NewQueue(context.Background(), rdb, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := rdb.Close(); err != nil { // moi lenh sau do deu loi "client is closed"
		t.Fatal(err)
	}
	ctx := context.Background()
	f := q.Fenced(1)
	checks := map[string]error{}
	_, checks["Join"] = q.Join(ctx, "ev", "id", "tok")
	_, checks["Status"] = q.Status(ctx, "ev", "tok")
	_, checks["Heartbeat"] = q.Heartbeat(ctx, "ev", "tok")
	_, checks["SweepDroppedAt"] = q.SweepDroppedAt(ctx, "ev", time.Now(), 10)
	_, checks["QueueDepth"] = q.QueueDepth(ctx, "ev")
	_, _, checks["SaleStart"] = q.SaleStart(ctx, "ev")
	_, checks["RoomConfigured"] = q.RoomConfigured(ctx, "ev")
	_, _, checks["Queue.RateOverride"] = q.RateOverride(ctx, "ev")
	checks["SetRateOverride"] = q.SetRateOverride(ctx, "ev", 1)
	checks["ClearRateOverride"] = q.ClearRateOverride(ctx, "ev")
	checks["MarkSoldOut"] = q.MarkSoldOut(ctx, "ev")
	_, checks["Admit"] = f.Admit(ctx, "ev", 1, time.Second)
	_, checks["Shuffle"] = f.Shuffle(ctx, "ev", 1)
	checks["SetAdmitRate"] = f.SetAdmitRate(ctx, "ev", 1)
	_, _, checks["AdmitRate"] = f.AdmitRate(ctx, "ev")
	_, _, checks["Fenced.RateOverride"] = f.RateOverride(ctx, "ev")
	_, checks["Fenced.SweepDropped"] = f.SweepDropped(ctx, "ev", 1)
	_, checks["OpsReader"] = redisadapter.NewOpsReader(rdb, nil).QueueOpsState(ctx, "ev", time.Now())
	for name, err := range checks {
		if err == nil {
			t.Errorf("%s: mong loi khi Redis khong dung duoc", name)
		}
		if errors.Is(err, domain.ErrFenced) {
			t.Errorf("%s: loi ha tang khong duoc bao thanh ErrFenced", name)
		}
	}
}

func TestNewQueue_RedisUnreachable_Errors(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	defer func() { _ = rdb.Close() }()
	if _, err := redisadapter.NewQueue(context.Background(), rdb, time.Hour); err == nil {
		t.Fatal("NewQueue phai tra loi khi khong nap duoc script len Redis")
	}
}
