//go:build integration

package redisadapter_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/libs/go/testx"
	redisadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/redis"
	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testx.Shutdown()
	os.Exit(code)
}

func setup(t *testing.T) (*redis.Client, *redisadapter.FeatureStore) {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: testx.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb, redisadapter.NewFeatureStore(rdb)
}

// uniq tranh dung khoa giua cac test chay chung mot Redis.
func uniq(t *testing.T, prefix string) string {
	t.Helper()
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

func record(t *testing.T, fs *redisadapter.FeatureStore, in domain.EvaluationInput) domain.BehaviorState {
	t.Helper()
	st, err := fs.RecordAndFetch(context.Background(), in)
	if err != nil {
		t.Fatalf("RecordAndFetch: %v", err)
	}
	return st
}

func ttlOf(t *testing.T, rdb *redis.Client, key string) time.Duration {
	t.Helper()
	d, err := rdb.TTL(context.Background(), key).Result()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// R1 can chuoi moc thoi gian TANG DAN, toi da 10 moc moi nhat, song 2 phut.
func TestTichHop_NhipRequest_TangDanVaGioiHan10(t *testing.T) {
	rdb, fs := setup(t)
	ev, id := uniq(t, "ev"), uniq(t, "id")

	var st domain.BehaviorState
	for i := int64(1); i <= 13; i++ {
		st = record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: id, NowMs: 1000 * i})
	}
	want := make([]int64, 0, 10)
	for i := int64(4); i <= 13; i++ {
		want = append(want, 1000*i)
	}
	if !slices.Equal(st.RequestTimestampsMs, want) {
		t.Fatalf("timestamps = %v, muon %v", st.RequestTimestampsMs, want)
	}
	tsKey := "ab:ts:" + ev + ":" + id
	if n, _ := rdb.LLen(context.Background(), tsKey).Result(); n != 10 {
		t.Fatalf("LLEN = %d, muon cat con 10", n)
	}
	if d := ttlOf(t, rdb, tsKey); d <= 0 || d > 2*time.Minute {
		t.Fatalf("TTL nhip = %v, muon (0, 2m]", d)
	}
}

// R4 theo thiet bi: dem so identity KHAC NHAU tren mot device_fp trong mot su kien.
func TestTichHop_ThietBi_DemIdentityKhacNhau(t *testing.T) {
	rdb, fs := setup(t)
	ev, fp := uniq(t, "ev"), uniq(t, "fp")

	for i := 0; i < 4; i++ {
		record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "id-" + strconv.Itoa(i), DeviceFP: fp, NowMs: 1})
	}
	// Cung identity gui lai khong lam tang dem.
	st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "id-0", DeviceFP: fp, NowMs: 2})
	if st.DeviceIdentityCount != 4 {
		t.Fatalf("DeviceIdentityCount = %d, muon 4", st.DeviceIdentityCount)
	}
	if d := ttlOf(t, rdb, "ab:dev:"+ev+":"+fp); d <= 0 || d > 5*time.Minute {
		t.Fatalf("TTL thiet bi = %v, muon (0, 5m]", d)
	}

	// Su kien khac co cua so rieng.
	other := record(t, fs, domain.EvaluationInput{EventID: uniq(t, "ev"), IdentityID: "id-9", DeviceFP: fp, NowMs: 1})
	if other.DeviceIdentityCount != 1 {
		t.Fatalf("su kien khac: DeviceIdentityCount = %d, muon 1", other.DeviceIdentityCount)
	}
}

// R4 theo mang: IPv4 gom theo /24, IPv6 theo /48; IP hong thi khong dem.
func TestTichHop_Subnet_GomTheoDai(t *testing.T) {
	_, fs := setup(t)
	ev := uniq(t, "ev")

	record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "a", IP: "198.51.100.7", NowMs: 1})
	record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "b", IP: "198.51.100.250", NowMs: 1})
	st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "c", IP: "198.51.100.33", NowMs: 1})
	if st.SubnetIdentityCount != 3 {
		t.Fatalf("cung /24: SubnetIdentityCount = %d, muon 3", st.SubnetIdentityCount)
	}
	if st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "d", IP: "198.51.101.7", NowMs: 1}); st.SubnetIdentityCount != 1 {
		t.Fatalf("khac /24: SubnetIdentityCount = %d, muon 1", st.SubnetIdentityCount)
	}

	record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "v6-a", IP: "2001:db8:aa:1::1", NowMs: 1})
	if st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "v6-b", IP: "2001:db8:aa:ffff::9", NowMs: 1}); st.SubnetIdentityCount != 2 {
		t.Fatalf("cung /48: SubnetIdentityCount = %d, muon 2", st.SubnetIdentityCount)
	}

	if st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "x", IP: "khong-phai-ip", NowMs: 1}); st.SubnetIdentityCount != 0 {
		t.Fatalf("IP hong: SubnetIdentityCount = %d, muon 0", st.SubnetIdentityCount)
	}
}

// R6: the dung chung tinh XUYEN su kien trong 24h.
func TestTichHop_The_DemXuyenSuKien(t *testing.T) {
	rdb, fs := setup(t)
	card := uniq(t, "card")

	record(t, fs, domain.EvaluationInput{EventID: uniq(t, "ev"), IdentityID: "a", NowMs: 1, Signals: domain.Signals{CardHash: card}})
	st := record(t, fs, domain.EvaluationInput{EventID: uniq(t, "ev"), IdentityID: "b", NowMs: 1, Signals: domain.Signals{CardHash: card}})
	if st.CardIdentityCount != 2 {
		t.Fatalf("CardIdentityCount = %d, muon 2", st.CardIdentityCount)
	}
	if d := ttlOf(t, rdb, "ab:card:"+card); d <= 23*time.Hour || d > 24*time.Hour {
		t.Fatalf("TTL the = %v, muon ~24h", d)
	}
}

// R7: cung chuoi chon ghe lap lai trong mot su kien thi dem tang dan, song 30 phut.
func TestTichHop_ChuoiGhe_DemSoLanLap(t *testing.T) {
	rdb, fs := setup(t)
	ev, seq := uniq(t, "ev"), uniq(t, "seq")

	for i, want := range []int{1, 2, 3} {
		st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: "id-" + strconv.Itoa(i), NowMs: 1,
			Signals: domain.Signals{SeatSequenceHash: seq}})
		if st.SeatRepeatCount != want {
			t.Fatalf("lan %d: SeatRepeatCount = %d, muon %d", i+1, st.SeatRepeatCount, want)
		}
	}
	if d := ttlOf(t, rdb, "ab:seat:"+ev+":"+seq); d <= 0 || d > 30*time.Minute {
		t.Fatalf("TTL chuoi ghe = %v, muon (0, 30m]", d)
	}
}

// Khong co tin hieu tuy chon thi khong tao khoa rac va dem bang 0.
func TestTichHop_KhongCoTinHieuThiKhongTaoKhoa(t *testing.T) {
	rdb, fs := setup(t)
	ev, id := uniq(t, "ev"), uniq(t, "id")

	st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: id, NowMs: 1})
	if st.DeviceIdentityCount != 0 || st.SubnetIdentityCount != 0 || st.CardIdentityCount != 0 ||
		st.SeatRepeatCount != 0 || st.Unblocked {
		t.Fatalf("state = %+v, muon toan 0", st)
	}
	keys, err := rdb.Keys(context.Background(), "ab:*"+ev+"*").Result()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(keys, []string{"ab:ts:" + ev + ":" + id}) {
		t.Fatalf("khoa tao ra = %v, muon chi khoa nhip", keys)
	}
}

// Go chan thu cong: co hieu luc cho dung (event, identity) va het han theo TTL.
func TestTichHop_GoChan_DungPhamViVaHetHan(t *testing.T) {
	rdb, fs := setup(t)
	ctx := context.Background()
	ev, id := uniq(t, "ev"), uniq(t, "id")

	if st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: id, NowMs: 1}); st.Unblocked {
		t.Fatal("chua go chan ma Unblocked = true")
	}
	if err := fs.MarkUnblocked(ctx, ev, id, 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: id, NowMs: 2}); !st.Unblocked {
		t.Fatal("da go chan ma Unblocked = false")
	}
	if d := ttlOf(t, rdb, "ab:unblock:"+ev+":"+id); d <= 23*time.Hour || d > 24*time.Hour {
		t.Fatalf("TTL go chan = %v, muon ~24h", d)
	}

	// Khong lan sang identity khac hay su kien khac.
	if st := record(t, fs, domain.EvaluationInput{EventID: ev, IdentityID: uniq(t, "id"), NowMs: 3}); st.Unblocked {
		t.Fatal("identity khac cung duoc go chan")
	}
	if st := record(t, fs, domain.EvaluationInput{EventID: uniq(t, "ev"), IdentityID: id, NowMs: 3}); st.Unblocked {
		t.Fatal("su kien khac cung duoc go chan")
	}

	// TTL ngan: het han thi quay lai bi cham diem binh thuong.
	ev2 := uniq(t, "ev")
	if err := fs.MarkUnblocked(ctx, ev2, id, 50*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if st := record(t, fs, domain.EvaluationInput{EventID: ev2, IdentityID: id, NowMs: 1}); st.Unblocked {
		t.Fatal("go chan da het han ma van Unblocked = true")
	}
}

// Redis chet: tra loi de tang app chuyen sang cham diem chi voi tin hieu request.
func TestTichHop_RedisDongKetNoiThiLoi(t *testing.T) {
	rdb, fs := setup(t)
	_ = rdb.Close()
	if _, err := fs.RecordAndFetch(context.Background(), domain.EvaluationInput{EventID: "e", IdentityID: "i", NowMs: 1}); err == nil {
		t.Fatal("Redis da dong ma RecordAndFetch khong loi")
	}
	if err := fs.MarkUnblocked(context.Background(), "e", "i", time.Hour); err == nil {
		t.Fatal("Redis da dong ma MarkUnblocked khong loi")
	}
}
