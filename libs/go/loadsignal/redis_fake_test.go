package loadsignal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Test Publisher/Reader (duong ghi va doc tin hieu qua Redis) bang mot Redis gia
// trong bo nho, khong can container.

type fakeHash struct {
	redis.Cmdable // cac lenh khac se panic: test chi duoc dung HSet/HGetAll/HDel
	mu            sync.Mutex
	data          map[string]string
	hsetErr       error
	getErr        error
	hdel          []string
}

func newFakeHash() *fakeHash { return &fakeHash{data: map[string]string{}} }

func (f *fakeHash) HSet(ctx context.Context, key string, values ...interface{}) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := redis.NewIntCmd(ctx)
	if f.hsetErr != nil {
		cmd.SetErr(f.hsetErr)
		return cmd
	}
	f.data[key+"|"+values[0].(string)] = string(values[1].([]byte))
	cmd.SetVal(1)
	return cmd
}

func (f *fakeHash) HGetAll(ctx context.Context, key string) *redis.MapStringStringCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := redis.NewMapStringStringCmd(ctx)
	if f.getErr != nil {
		cmd.SetErr(f.getErr)
		return cmd
	}
	out := map[string]string{}
	for k, v := range f.data {
		if pod, ok := strings.CutPrefix(k, key+"|"); ok {
			out[pod] = v
		}
	}
	cmd.SetVal(out)
	return cmd
}

func (f *fakeHash) HDel(ctx context.Context, key string, fields ...string) *redis.IntCmd {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hdel = append(f.hdel, fields...)
	for _, p := range fields {
		delete(f.data, key+"|"+p)
	}
	cmd := redis.NewIntCmd(ctx)
	cmd.SetVal(int64(len(fields)))
	return cmd
}

func putSnap(t *testing.T, f *fakeHash, key string, s Snapshot) {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	f.data[key+"|"+s.Pod] = string(raw)
}

func quietLog() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func TestPublisher_GhiAnhChupVaoKeyMacDinh(t *testing.T) {
	rdb := newFakeHash()
	rec := NewRecorder()
	rec.Observe(120*time.Millisecond, false)
	rec.Observe(80*time.Millisecond, true)

	p := NewPublisher(rdb, "", "pod-a", rec, func() float64 { return 0.7 }, nil)
	if err := p.publish(context.Background()); err != nil {
		t.Fatal(err)
	}

	raw, ok := rdb.data[DefaultKey+"|pod-a"]
	if !ok {
		t.Fatalf("key rong phai dung DefaultKey, du lieu: %v", rdb.data)
	}
	var s Snapshot
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	if s.Pod != "pod-a" || s.Requests != 2 || s.Errors != 1 || s.PoolUsage != 0.7 {
		t.Errorf("anh chup sai: %+v", s)
	}
	if s.P99Ms < 119 || s.P99Ms > 121 {
		t.Errorf("p99 = %v, mong ~120", s.P99Ms)
	}
}

func TestPublisher_PoolNilTinhLa0(t *testing.T) {
	rdb := newFakeHash()
	p := NewPublisher(rdb, "k", "pod-a", NewRecorder(), nil, nil)
	if err := p.publish(context.Background()); err != nil {
		t.Fatal(err)
	}
	var s Snapshot
	_ = json.Unmarshal([]byte(rdb.data["k|pod-a"]), &s)
	if s.PoolUsage != 0 {
		t.Errorf("pool nil phai la 0, nhan %v", s.PoolUsage)
	}
}

func TestPublisher_LoiRedisDuocTraVe(t *testing.T) {
	rdb := newFakeHash()
	rdb.hsetErr = errors.New("redis down")
	p := NewPublisher(rdb, "k", "pod-a", NewRecorder(), nil, quietLog())
	if err := p.publish(context.Background()); !errors.Is(err, rdb.hsetErr) {
		t.Errorf("mong loi goc, nhan %v", err)
	}
}

func TestPublisher_RunGhiNgayLapTucVaDungKhiCtxHuy(t *testing.T) {
	rdb := newFakeHash()
	p := NewPublisher(rdb, "k", "pod-a", NewRecorder(), nil, quietLog())
	p.interval = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()

	deadline := time.After(3 * time.Second)
	for {
		rdb.mu.Lock()
		_, ok := rdb.data["k|pod-a"]
		rdb.mu.Unlock()
		if ok {
			break
		}
		select {
		case <-deadline:
			t.Fatal("Run khong ghi anh chup")
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run khong dung khi ctx huy")
	}
}

func TestPublisher_RunKhongDungKhiLoiGhi(t *testing.T) {
	rdb := newFakeHash()
	rdb.hsetErr = errors.New("redis down")
	p := NewPublisher(rdb, "k", "pod-a", NewRecorder(), nil, quietLog())
	p.interval = 5 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	select {
	case <-done: // chi dung vi ctx het han, khong phai vi loi ghi
	case <-time.After(3 * time.Second):
		t.Fatal("Run phai thoat khi ctx het han")
	}
}

func TestReader_GopNhieuPod_P99TeNhatPoolCaoNhat(t *testing.T) {
	rdb := newFakeHash()
	now := time.UnixMilli(1_000_000)
	putSnap(t, rdb, "k", Snapshot{Pod: "a", AtMs: now.UnixMilli() - 500, Requests: 100, Errors: 5, P99Ms: 200, PoolUsage: 0.3})
	putSnap(t, rdb, "k", Snapshot{Pod: "b", AtMs: now.UnixMilli() - 100, Requests: 300, Errors: 15, P99Ms: 900, PoolUsage: 0.8})

	r := NewReader(rdb, "k", 3*time.Second)
	r.now = func() time.Time { return now }
	a, err := r.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if a.Pods != 2 || a.Requests != 400 || a.Errors != 20 {
		t.Errorf("tong sai: %+v", a)
	}
	if a.P99 != 900*time.Millisecond {
		t.Errorf("P99 phai la cua pod te nhat, nhan %v", a.P99)
	}
	if a.PoolUsage != 0.8 {
		t.Errorf("PoolUsage phai la pod cao nhat, nhan %v", a.PoolUsage)
	}
	if a.ErrorRate != 0.05 {
		t.Errorf("ErrorRate = %v, mong 20/400", a.ErrorRate)
	}
}

func TestReader_BoQuaPodCuVaDonPodChetLauVaRac(t *testing.T) {
	rdb := newFakeHash()
	now := time.UnixMilli(10_000_000)
	maxAge := 3 * time.Second
	putSnap(t, rdb, "k", Snapshot{Pod: "fresh", AtMs: now.UnixMilli() - 1000, Requests: 10})
	putSnap(t, rdb, "k", Snapshot{Pod: "stale-short", AtMs: now.UnixMilli() - 5000, Requests: 999}) // cu nhung chua chet han
	putSnap(t, rdb, "k", Snapshot{Pod: "dead", AtMs: now.UnixMilli() - 60_000, Requests: 999})      // > 10*maxAge
	rdb.data["k|garbage"] = "{not json"

	r := NewReader(rdb, "k", maxAge)
	r.now = func() time.Time { return now }
	a, err := r.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if a.Pods != 1 || a.Requests != 10 {
		t.Errorf("chi pod fresh duoc tinh: %+v", a)
	}
	got := map[string]bool{}
	for _, p := range rdb.hdel {
		got[p] = true
	}
	if !got["dead"] || !got["garbage"] {
		t.Errorf("phai don pod chet va ban ghi rac, da xoa %v", rdb.hdel)
	}
	if got["stale-short"] || got["fresh"] {
		t.Errorf("khong duoc xoa pod chi hoi cu hoac con moi: %v", rdb.hdel)
	}
}

func TestReader_KhongPodNaoConMoi_ErrNoSignal(t *testing.T) {
	rdb := newFakeHash()
	now := time.UnixMilli(10_000_000)
	putSnap(t, rdb, "k", Snapshot{Pod: "old", AtMs: now.UnixMilli() - 5000})

	r := NewReader(rdb, "k", 3*time.Second)
	r.now = func() time.Time { return now }
	if _, err := r.Read(context.Background()); !errors.Is(err, ErrNoSignal) {
		t.Errorf("mong ErrNoSignal (khong biet != khoe), nhan %v", err)
	}
}

func TestReader_HashRong_ErrNoSignalVaKeyMacDinh(t *testing.T) {
	r := NewReader(newFakeHash(), "", time.Second)
	if r.key != DefaultKey {
		t.Errorf("key = %q", r.key)
	}
	if _, err := r.Read(context.Background()); !errors.Is(err, ErrNoSignal) {
		t.Errorf("mong ErrNoSignal, nhan %v", err)
	}
}

func TestReader_LoiRedisBocLoiGoc(t *testing.T) {
	rdb := newFakeHash()
	rdb.getErr = errors.New("redis down")
	_, err := NewReader(rdb, "k", time.Second).Read(context.Background())
	if !errors.Is(err, rdb.getErr) {
		t.Errorf("mong loi goc duoc boc, nhan %v", err)
	}
	if errors.Is(err, ErrNoSignal) {
		t.Error("loi Redis khac ErrNoSignal")
	}
}
