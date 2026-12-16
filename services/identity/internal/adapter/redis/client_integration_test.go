//go:build integration

package redis_test

import (
	"context"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/testx"
	"github.com/eventflow/eventflow/services/identity/internal/adapter/redis"
	goredis "github.com/redis/go-redis/v9"
)

func newClient(t *testing.T) (redis.Client, *goredis.Client) {
	t.Helper()
	rdb := goredis.NewClient(&goredis.Options{Addr: testx.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	return redis.NewRedisClient(rdb), rdb
}

func TestOTP_LuuDocXoaVaHetHan(t *testing.T) {
	c, rdb := newClient(t)
	ctx := context.Background()

	if err := c.SetOTP(ctx, "0912000001", "123456", time.Minute); err != nil {
		t.Fatal(err)
	}
	if got, err := c.GetOTP(ctx, "0912000001"); err != nil || got != "123456" {
		t.Fatalf("GetOTP = %q %v", got, err)
	}
	// Khoa co tien to otp: de bot Telegram va web dung chung khong gian ten.
	if v, err := rdb.Get(ctx, "otp:0912000001").Result(); err != nil || v != "123456" {
		t.Fatalf("khoa redis phai la otp:<id>, nhan %q %v", v, err)
	}
	if ttl := rdb.TTL(ctx, "otp:0912000001").Val(); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("TTL = %v", ttl)
	}

	if err := c.DeleteOTP(ctx, "0912000001"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetOTP(ctx, "0912000001"); err != goredis.Nil {
		t.Fatalf("sau khi xoa GetOTP phai tra redis.Nil, nhan %v", err)
	}

	if err := c.SetOTP(ctx, "ngan-han", "999999", 50*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if _, err := c.GetOTP(ctx, "ngan-han"); err != goredis.Nil {
		t.Fatalf("OTP het han phai tra redis.Nil, nhan %v", err)
	}
}

func TestIncrementRateLimit_DemVaDatTTLMotLan(t *testing.T) {
	c, rdb := newClient(t)
	ctx := context.Background()
	key := "rl:test:" + time.Now().Format("150405.000000")

	for want := int64(1); want <= 3; want++ {
		got, err := c.IncrementRateLimit(ctx, key, time.Minute)
		if err != nil || got != want {
			t.Fatalf("lan %d: got %d err %v", want, got, err)
		}
		if want == 1 {
			// Dat TTL ngay lan dau; cua so khong duoc keo dai o cac lan sau.
			time.Sleep(1100 * time.Millisecond)
		}
	}
	ttl := rdb.TTL(ctx, key).Val()
	if ttl <= 0 || ttl > 59*time.Second {
		t.Fatalf("TTL phai duoc dat o lan dau va khong bi gia han, nhan %v", ttl)
	}
}

func TestRedis_KetNoiHongTraLoi(t *testing.T) {
	rdb := goredis.NewClient(&goredis.Options{Addr: "127.0.0.1:1", DialTimeout: 100 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	c := redis.NewRedisClient(rdb)
	ctx := context.Background()
	if err := c.SetOTP(ctx, "x", "1", time.Minute); err == nil {
		t.Fatal("SetOTP phai loi")
	}
	if _, err := c.GetOTP(ctx, "x"); err == nil {
		t.Fatal("GetOTP phai loi")
	}
	if err := c.DeleteOTP(ctx, "x"); err == nil {
		t.Fatal("DeleteOTP phai loi")
	}
	if n, err := c.IncrementRateLimit(ctx, "x", time.Minute); err == nil || n != 0 {
		t.Fatalf("IncrementRateLimit: %d %v", n, err)
	}
}
