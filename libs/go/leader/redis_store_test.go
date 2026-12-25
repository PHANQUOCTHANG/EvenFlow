package leader

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Test cau noi giua Elector va Redis: New kiem cau hinh, redisStore truyen dung
// KEYS/ARGV cho script, va cac nhanh loi cua vong doi (acquire loi, release loi).

// scripter ghi lai lenh EVALSHA va tra ve gia tri da dat.
type scripter struct {
	mu   sync.Mutex
	val  any
	err  error
	keys [][]string
	args [][]any
}

func (s *scripter) record(ctx context.Context, keys []string, args []any) *redis.Cmd {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys = append(s.keys, keys)
	s.args = append(s.args, args)
	cmd := redis.NewCmd(ctx)
	if s.err != nil {
		cmd.SetErr(s.err)
		return cmd
	}
	cmd.SetVal(s.val)
	return cmd
}

func (s *scripter) Eval(ctx context.Context, _ string, keys []string, args ...interface{}) *redis.Cmd {
	return s.record(ctx, keys, args)
}
func (s *scripter) EvalSha(ctx context.Context, _ string, keys []string, args ...interface{}) *redis.Cmd {
	return s.record(ctx, keys, args)
}
func (s *scripter) EvalRO(ctx context.Context, _ string, keys []string, args ...interface{}) *redis.Cmd {
	return s.record(ctx, keys, args)
}
func (s *scripter) EvalShaRO(ctx context.Context, _ string, keys []string, args ...interface{}) *redis.Cmd {
	return s.record(ctx, keys, args)
}
func (s *scripter) ScriptExists(ctx context.Context, _ ...string) *redis.BoolSliceCmd {
	return redis.NewBoolSliceCmd(ctx)
}
func (s *scripter) ScriptLoad(ctx context.Context, _ string) *redis.StringCmd {
	return redis.NewStringCmd(ctx)
}

func goodConfig() Config {
	return Config{LockKey: "lock", EpochKey: "epoch", ID: "pod-1", TTL: 10 * time.Second, RenewEvery: 3 * time.Second}
}

func TestNew_TuChoiCauHinhSai(t *testing.T) {
	cases := map[string]func(*Config){
		"thieu LockKey":          func(c *Config) { c.LockKey = "" },
		"thieu EpochKey":         func(c *Config) { c.EpochKey = "" },
		"thieu ID":               func(c *Config) { c.ID = "" },
		"TTL khong duong":        func(c *Config) { c.TTL = 0 },
		"RenewEvery khong duong": func(c *Config) { c.RenewEvery = 0 },
		"RenewEvery > TTL/2":     func(c *Config) { c.RenewEvery = 6 * time.Second },
	}
	for name, mutate := range cases {
		cfg := goodConfig()
		mutate(&cfg)
		if e, err := New(&scripter{}, cfg, nil); err == nil || e != nil {
			t.Errorf("%s: mong loi, nhan e=%v err=%v", name, e, err)
		}
	}
}

func TestNew_CauHinhDungVaLoggerMacDinh(t *testing.T) {
	e, err := New(&scripter{}, goodConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if e.log == nil || e.now == nil || e.st == nil {
		t.Errorf("Elector chua duoc khoi tao day du: %+v", e)
	}
	// RenewEvery == TTL/2 la ranh gioi hop le (gia han hai lan moi lease).
	cfg := goodConfig()
	cfg.RenewEvery = cfg.TTL / 2
	if _, err := New(&scripter{}, cfg, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Errorf("RenewEvery = TTL/2 phai hop le: %v", err)
	}
}

func TestRedisStore_AcquireTruyenKeysVaTTLms(t *testing.T) {
	sc := &scripter{val: int64(1700000000123)}
	st := &redisStore{rdb: sc, lock: "lock", epoch: "epoch"}

	epoch, err := st.acquire(context.Background(), "pod-1", 10*time.Second)
	if err != nil || epoch != 1700000000123 {
		t.Fatalf("epoch=%d err=%v", epoch, err)
	}
	if len(sc.keys[0]) != 2 || sc.keys[0][0] != "lock" || sc.keys[0][1] != "epoch" {
		t.Errorf("KEYS = %v", sc.keys[0])
	}
	if sc.args[0][0] != "pod-1" || sc.args[0][1] != int64(10000) {
		t.Errorf("ARGV = %v, mong [pod-1 10000]", sc.args[0])
	}
}

func TestRedisStore_AcquireLoiRedis(t *testing.T) {
	boom := errors.New("redis down")
	st := &redisStore{rdb: &scripter{err: boom}, lock: "l", epoch: "e"}
	if _, err := st.acquire(context.Background(), "x", time.Second); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

func TestRedisStore_RenewChiTrueKhiScriptTra1(t *testing.T) {
	for val, want := range map[int64]bool{1: true, 0: false} {
		sc := &scripter{val: val}
		st := &redisStore{rdb: sc, lock: "lock", epoch: "epoch"}
		ok, err := st.renew(context.Background(), "pod-1", 5*time.Second)
		if err != nil || ok != want {
			t.Errorf("script tra %d: ok=%v err=%v, mong %v", val, ok, err, want)
		}
		if len(sc.keys[0]) != 1 || sc.keys[0][0] != "lock" || sc.args[0][1] != int64(5000) {
			t.Errorf("renew chi dung khoa lock, keys=%v args=%v", sc.keys[0], sc.args[0])
		}
	}
	boom := errors.New("redis down")
	ok, err := (&redisStore{rdb: &scripter{err: boom}}).renew(context.Background(), "x", time.Second)
	if ok || !errors.Is(err, boom) {
		t.Errorf("loi Redis: ok=%v err=%v", ok, err)
	}
}

func TestRedisStore_ReleaseChiDongVaoKhoaVaBaoLoi(t *testing.T) {
	sc := &scripter{val: int64(1)}
	st := &redisStore{rdb: sc, lock: "lock", epoch: "epoch"}
	if err := st.release(context.Background(), "pod-1"); err != nil {
		t.Fatal(err)
	}
	if len(sc.keys[0]) != 1 || sc.keys[0][0] != "lock" || sc.args[0][0] != "pod-1" {
		t.Errorf("release phai gui [lock] / pod-1: %v %v", sc.keys[0], sc.args[0])
	}
	boom := errors.New("redis down")
	if err := (&redisStore{rdb: &scripter{err: boom}}).release(context.Background(), "x"); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

// flakyStore: acquire loi vai lan dau; release co the loi.
type flakyStore struct {
	*fakeStore
	acquireFails int
	releaseErr   error
}

func (f *flakyStore) acquire(ctx context.Context, id string, ttl time.Duration) (int64, error) {
	if f.acquires.Load() < int32(f.acquireFails) {
		f.acquires.Add(1)
		return 0, errors.New("redis down")
	}
	return f.fakeStore.acquire(ctx, id, ttl)
}

func (f *flakyStore) release(ctx context.Context, id string) error {
	if f.releaseErr != nil {
		return f.releaseErr
	}
	return f.fakeStore.release(ctx, id)
}

func TestRun_AcquireLoi_ThuLaiRoiLamLeader(t *testing.T) {
	st := &flakyStore{fakeStore: &fakeStore{}, acquireFails: 2}
	e := newTestElector(st)
	started := make(chan struct{})
	var once sync.Once

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = e.Run(ctx, func(c context.Context, _ int64) error {
			once.Do(func() { close(started) })
			<-c.Done()
			return c.Err()
		})
	}()
	within(t, 2*time.Second, "lam leader sau khi acquire loi", started)
	if st.acquires.Load() < 3 {
		t.Errorf("phai thu lai acquire, so lan = %d", st.acquires.Load())
	}
}

func TestRun_NhaKhoaLoi_VanTiepTucVongDoi(t *testing.T) {
	st := &flakyStore{fakeStore: &fakeStore{}, releaseErr: errors.New("redis down")}
	e := newTestElector(st)
	var runs int32
	var mu sync.Mutex
	twice := make(chan struct{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = e.Run(ctx, func(context.Context, int64) error {
			mu.Lock()
			runs++
			if runs == 2 {
				close(twice)
			}
			mu.Unlock()
			return errors.New("het viec") // ket thuc ngay voi loi: phai nha khoa roi tranh lai
		})
	}()
	within(t, 2*time.Second, "tro lai lam leader lan hai du nha khoa loi", twice)
}
