//go:build integration

package redisadapter_test

// EV-205 - FeatureStore tren Redis that (testcontainers): cua so tin hieu R1/R4/R6/R7 va co mo khoa (unblock).

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/libs/go/testx"
	redisadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/redis"
	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

func newStore(t *testing.T) (*redisadapter.FeatureStore, *redis.Client) {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: testx.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	return redisadapter.NewFeatureStore(rdb), rdb
}

func input(event, identity string) domain.EvaluationInput {
	return domain.EvaluationInput{EventID: event, IdentityID: identity, NowMs: 1000}
}

// Moi lan ghi them 1 moc thoi gian; tra ve theo thu tu TANG DAN (cu -> moi) de rule nhip (R1) tinh khoang cach.
func TestRecordAndFetch_TimestampsAscending(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	ev, id := uuid.NewString(), uuid.NewString()
	var st domain.BehaviorState
	for _, ms := range []int64{100, 250, 400} {
		in := input(ev, id)
		in.NowMs = ms
		var err error
		if st, err = s.RecordAndFetch(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	want := []int64{100, 250, 400}
	if len(st.RequestTimestampsMs) != 3 {
		t.Fatalf("timestamps = %v, mong %v", st.RequestTimestampsMs, want)
	}
	for i, v := range want {
		if st.RequestTimestampsMs[i] != v {
			t.Fatalf("timestamps = %v, mong %v", st.RequestTimestampsMs, want)
		}
	}
	if st.Unblocked || st.DeviceIdentityCount != 0 || st.SubnetIdentityCount != 0 || st.CardIdentityCount != 0 || st.SeatRepeatCount != 0 {
		t.Errorf("khong co tin hieu thiet bi/IP/the/ghe thi cac bo dem phai 0: %+v", st)
	}
}

// Chi giu 10 moc moi nhat va dat TTL cho khoa nhip.
func TestRecordAndFetch_KeepsOnlyLast10_WithTTL(t *testing.T) {
	s, rdb := newStore(t)
	ctx := context.Background()
	ev, id := uuid.NewString(), uuid.NewString()
	var st domain.BehaviorState
	for i := int64(1); i <= 15; i++ {
		in := input(ev, id)
		in.NowMs = i
		var err error
		if st, err = s.RecordAndFetch(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if len(st.RequestTimestampsMs) != 10 || st.RequestTimestampsMs[0] != 6 || st.RequestTimestampsMs[9] != 15 {
		t.Fatalf("mong 10 moc moi nhat [6..15], nhan %v", st.RequestTimestampsMs)
	}
	ttl, err := rdb.TTL(ctx, "ab:ts:"+ev+":"+id).Result()
	if err != nil || ttl <= 0 || ttl > 2*time.Minute {
		t.Errorf("ttl khoa nhip = %v err=%v, mong (0, 2m]", ttl, err)
	}
}

// R4/R6: dem so identity khac nhau cung thiet bi / cung subnet /24 (dem tap hop nen cung identity khong tang dem).
func TestRecordAndFetch_DeviceAndSubnetCounts_DistinctIdentities(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	ev := uuid.NewString()
	fp := "fp-" + uuid.NewString()
	var st domain.BehaviorState
	for i, id := range []string{"id-a", "id-b", "id-b", "id-c"} {
		in := input(ev, id)
		in.DeviceFP = fp
		in.IP = "203.0.113." + string(rune('1'+i)) // cung /24
		var err error
		if st, err = s.RecordAndFetch(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if st.DeviceIdentityCount != 3 || st.SubnetIdentityCount != 3 {
		t.Errorf("device=%d subnet=%d, mong 3 identity khac nhau moi loai", st.DeviceIdentityCount, st.SubnetIdentityCount)
	}

	// Khac subnet /24 => bo dem rieng.
	other := input(ev, "id-d")
	other.IP = "198.51.100.7"
	st, err := s.RecordAndFetch(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	if st.SubnetIdentityCount != 1 || st.DeviceIdentityCount != 0 {
		t.Errorf("subnet khac phai dem rieng: %+v", st)
	}

	// IP khong hop le => bo qua tin hieu subnet, khong loi.
	bad := input(ev, "id-e")
	bad.IP = "not-an-ip"
	if st, err = s.RecordAndFetch(ctx, bad); err != nil || st.SubnetIdentityCount != 0 {
		t.Errorf("IP sai: st=%+v err=%v", st, err)
	}
}

// Bo dem tach theo su kien: cung thiet bi o su kien khac khong cong don.
func TestRecordAndFetch_DeviceCountIsPerEvent(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	fp := "fp-" + uuid.NewString()
	in1 := input(uuid.NewString(), "id-1")
	in1.DeviceFP = fp
	in2 := input(uuid.NewString(), "id-2")
	in2.DeviceFP = fp
	if _, err := s.RecordAndFetch(ctx, in1); err != nil {
		t.Fatal(err)
	}
	st, err := s.RecordAndFetch(ctx, in2)
	if err != nil || st.DeviceIdentityCount != 1 {
		t.Fatalf("st=%+v err=%v, mong dem 1 (su kien khac nhau)", st, err)
	}
}

// R-card: cung the (hash) dung boi nhieu identity; R7: cung chuoi chon ghe lap lai (INCR).
func TestRecordAndFetch_CardHashAndSeatSequence(t *testing.T) {
	s, rdb := newStore(t)
	ctx := context.Background()
	ev := uuid.NewString()
	card := "card-" + uuid.NewString()
	seat := "seat-" + uuid.NewString()
	var st domain.BehaviorState
	for _, id := range []string{"u1", "u2", "u1"} {
		in := input(ev, id)
		in.Signals.CardHash = card
		in.Signals.SeatSequenceHash = seat
		var err error
		if st, err = s.RecordAndFetch(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if st.CardIdentityCount != 2 {
		t.Errorf("CardIdentityCount = %d, mong 2 identity khac nhau", st.CardIdentityCount)
	}
	if st.SeatRepeatCount != 3 {
		t.Errorf("SeatRepeatCount = %d, mong 3 (INCR moi lan)", st.SeatRepeatCount)
	}
	if ttl, err := rdb.TTL(ctx, "ab:card:"+card).Result(); err != nil || ttl < 23*time.Hour {
		t.Errorf("ttl the = %v err=%v, mong ~24h", ttl, err)
	}
	if ttl, err := rdb.TTL(ctx, "ab:seat:"+ev+":"+seat).Result(); err != nil || ttl <= 0 || ttl > 30*time.Minute {
		t.Errorf("ttl chuoi ghe = %v err=%v, mong (0, 30m]", ttl, err)
	}
}

// MarkUnblocked dat co co TTL; RecordAndFetch phan anh Unblocked, rieng cho tung (event, identity).
func TestMarkUnblocked_ReflectedInFetch_WithTTL(t *testing.T) {
	s, rdb := newStore(t)
	ctx := context.Background()
	ev, id := uuid.NewString(), uuid.NewString()
	st, err := s.RecordAndFetch(ctx, input(ev, id))
	if err != nil || st.Unblocked {
		t.Fatalf("truoc khi mo khoa: %+v err=%v", st, err)
	}
	if err := s.MarkUnblocked(ctx, ev, id, 90*time.Second); err != nil {
		t.Fatal(err)
	}
	if st, err = s.RecordAndFetch(ctx, input(ev, id)); err != nil || !st.Unblocked {
		t.Fatalf("sau khi mo khoa: %+v err=%v", st, err)
	}
	if st, err = s.RecordAndFetch(ctx, input(ev, uuid.NewString())); err != nil || st.Unblocked {
		t.Errorf("identity khac khong duoc mo khoa: %+v err=%v", st, err)
	}
	if ttl, err := rdb.TTL(ctx, "ab:unblock:"+ev+":"+id).Result(); err != nil || ttl <= 0 || ttl > 90*time.Second {
		t.Errorf("ttl co mo khoa = %v err=%v, mong (0, 90s]", ttl, err)
	}
}

func TestFeatureStore_RedisDown_ReturnsErrors(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	s := redisadapter.NewFeatureStore(rdb)
	if _, err := s.RecordAndFetch(context.Background(), input("e", "i")); err == nil {
		t.Error("RecordAndFetch phai tra loi khi Redis khong ket noi duoc")
	}
	if err := s.MarkUnblocked(context.Background(), "e", "i", time.Minute); err == nil {
		t.Error("MarkUnblocked phai tra loi khi Redis khong ket noi duoc")
	}
}
