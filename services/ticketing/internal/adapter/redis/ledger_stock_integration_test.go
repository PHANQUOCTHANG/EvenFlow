//go:build integration

package redisadapter_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	redisadapter "github.com/eventflow/eventflow/services/ticketing/internal/adapter/redis"
	"github.com/eventflow/eventflow/services/ticketing/internal/port"
)

func invKeyOf(eventID, tt string) string { return fmt.Sprintf("inv:{%s}:tt:%s", eventID, tt) }
func metaKeyOf(eventID string) string    { return fmt.Sprintf("wr:{%s}:meta", eventID) }
func holdHashOf(eventID string) string   { return fmt.Sprintf("hold:{%s}:h", eventID) }
func holdForReq(ev, tt string, qty, start int) port.HoldRequest {
	return port.HoldRequest{
		EventID: ev, TicketTypeID: tt, IdentityID: uuid.NewString(), HoldID: uuid.NewString(),
		Quantity: qty, TTL: 10 * time.Minute, BucketCount: 4, StartBucket: start,
	}
}

func cancelledCtx() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestGate_Snapshot_TonKhoVaHoldDangSong(t *testing.T) {
	gate, _ := setupTestGate(t)
	ctx := context.Background()
	ev, ttA, ttB := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if err := gate.SeedInventory(ctx, ev, ttA, map[int]int{0: 5, 1: 5}); err != nil {
		t.Fatal(err)
	}
	if err := gate.SeedInventory(ctx, ev, ttB, map[int]int{2: 7}); err != nil {
		t.Fatal(err)
	}
	req := holdForReq(ev, ttA, 3, 0)
	if res, err := gate.Hold(ctx, req); err != nil || res.Status != port.HoldOK {
		t.Fatalf("Hold = %+v, %v", res, err)
	}

	snap, err := gate.Snapshot(ctx, ev, []string{ttA, ttB})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Inventory[ttA][0] != 2 || snap.Inventory[ttA][1] != 5 || snap.Inventory[ttB][2] != 7 {
		t.Errorf("ton kho = %v", snap.Inventory)
	}
	h, ok := snap.Holds[req.HoldID]
	if len(snap.Holds) != 1 || !ok || h.TicketTypeID != ttA || h.Bucket != 0 || h.Quantity != 3 {
		t.Errorf("holds = %+v", snap.Holds)
	}
}

func TestGate_Snapshot_DuLieuHongBaoLoi(t *testing.T) {
	gate, rdb := setupTestGate(t)
	ctx := context.Background()
	ev, tt := uuid.NewString(), uuid.NewString()

	rdb.HSet(ctx, invKeyOf(ev, tt), "abc", "5")
	if _, err := gate.Snapshot(ctx, ev, []string{tt}); err == nil {
		t.Error("bucket khong phai so phai bao loi")
	}
	rdb.Del(ctx, invKeyOf(ev, tt))
	rdb.HSet(ctx, invKeyOf(ev, tt), "0", "x")
	if _, err := gate.Snapshot(ctx, ev, []string{tt}); err == nil {
		t.Error("ton kho khong phai so phai bao loi")
	}
	rdb.Del(ctx, invKeyOf(ev, tt))
	rdb.HSet(ctx, holdHashOf(ev), "h1", "{not json")
	if _, err := gate.Snapshot(ctx, ev, []string{tt}); err == nil {
		t.Error("hold json hong phai bao loi")
	}
	if _, err := gate.Snapshot(cancelledCtx(), ev, []string{tt}); err == nil {
		t.Error("ctx da huy phai bao loi")
	}
}

func TestGate_Remaining_CongBucketVaChuaNapLa0(t *testing.T) {
	gate, rdb := setupTestGate(t)
	ctx := context.Background()
	ev, seeded, unseeded := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if err := gate.SeedInventory(ctx, ev, seeded, map[int]int{0: 4, 1: 6, 2: 0}); err != nil {
		t.Fatal(err)
	}
	// Ton am (dong bo loi) khong duoc lam giam tong.
	rdb.HSet(ctx, invKeyOf(ev, seeded), "3", "-2")

	got, err := gate.Remaining(ctx, ev, []string{seeded, unseeded})
	if err != nil {
		t.Fatal(err)
	}
	if got[seeded] != 10 || got[unseeded] != 0 {
		t.Errorf("Remaining = %v, muon seeded=10 unseeded=0", got)
	}

	rdb.HSet(ctx, invKeyOf(ev, seeded), "4", "zz")
	if _, err := gate.Remaining(ctx, ev, []string{seeded}); err == nil {
		t.Error("ton kho khong phai so phai bao loi")
	}
	if _, err := gate.Remaining(cancelledCtx(), ev, []string{seeded}); err == nil {
		t.Error("ctx da huy phai bao loi")
	}
}

func TestGate_AdjustInventory_KhongDeAmVaGiaoHoanVoiHold(t *testing.T) {
	gate, rdb := setupTestGate(t)
	ctx := context.Background()
	ev, tt := uuid.NewString(), uuid.NewString()
	if err := gate.SeedInventory(ctx, ev, tt, map[int]int{0: 5}); err != nil {
		t.Fatal(err)
	}

	if n, err := gate.AdjustInventory(ctx, ev, tt, 0, 3); err != nil || n != 8 {
		t.Errorf("+3 = %d, %v; muon 8", n, err)
	}
	if n, err := gate.AdjustInventory(ctx, ev, tt, 0, -100); err != nil || n != 0 {
		t.Errorf("-100 = %d, %v; muon 0 (khong am)", n, err)
	}
	if v := rdb.HGet(ctx, invKeyOf(ev, tt), "0").Val(); v != "0" {
		t.Errorf("ton kho Redis = %q, muon 0", v)
	}
	// Bucket chua co coi nhu 0.
	if n, err := gate.AdjustInventory(ctx, ev, tt, 7, 2); err != nil || n != 2 {
		t.Errorf("bucket moi = %d, %v; muon 2", n, err)
	}
	if _, err := gate.AdjustInventory(cancelledCtx(), ev, tt, 0, 1); err == nil {
		t.Error("ctx da huy phai bao loi")
	}
}

func TestGate_TryReconcileLock_MotNguoiGiuTrongTTL(t *testing.T) {
	gate, rdb := setupTestGate(t)
	ctx := context.Background()
	ev, other := uuid.NewString(), uuid.NewString()

	if ok, err := gate.TryReconcileLock(ctx, ev, time.Minute); err != nil || !ok {
		t.Fatalf("lan 1 = %v, %v; muon duoc khoa", ok, err)
	}
	if ok, err := gate.TryReconcileLock(ctx, ev, time.Minute); err != nil || ok {
		t.Errorf("lan 2 = %v, %v; khoa dang giu phai bi tu choi", ok, err)
	}
	if ok, err := gate.TryReconcileLock(ctx, other, time.Minute); err != nil || !ok {
		t.Errorf("su kien khac = %v, %v; khoa doc lap theo su kien", ok, err)
	}
	if ttl := rdb.TTL(ctx, fmt.Sprintf("recon:{%s}:lock", ev)).Val(); ttl <= 0 || ttl > time.Minute {
		t.Errorf("TTL khoa = %v, muon (0, 1m]", ttl)
	}
	if _, err := gate.TryReconcileLock(cancelledCtx(), ev, time.Minute); err == nil {
		t.Error("ctx da huy phai bao loi")
	}
}

func TestGate_Stock(t *testing.T) {
	gate, rdb := setupTestGate(t)
	ctx := context.Background()
	ev, ttA, ttB := uuid.NewString(), uuid.NewString(), uuid.NewString()

	if info, err := gate.Stock(ctx, ev, nil); err != nil || info.Seeded || info.Total != 0 {
		t.Errorf("khong hang ve = %+v, %v", info, err)
	}
	if err := gate.SeedInventory(ctx, ev, ttA, map[int]int{0: 5, 1: 5}); err != nil {
		t.Fatal(err)
	}
	// ttB chua nap: Seeded=false, de Total=0 khong bi hieu lam la het ve.
	info, err := gate.Stock(ctx, ev, []string{ttA, ttB})
	if err != nil || info.Seeded || info.Total != 10 || info.ActiveHolds != 0 {
		t.Errorf("mot hang chua nap = %+v, %v", info, err)
	}
	if err := gate.SeedInventory(ctx, ev, ttB, map[int]int{0: 4}); err != nil {
		t.Fatal(err)
	}
	if res, err := gate.Hold(ctx, holdForReq(ev, ttA, 2, 0)); err != nil || res.Status != port.HoldOK {
		t.Fatalf("Hold = %+v, %v", res, err)
	}
	info, err = gate.Stock(ctx, ev, []string{ttA, ttB})
	if err != nil || !info.Seeded || info.Total != 12 || info.ActiveHolds != 1 {
		t.Errorf("sau hold = %+v, %v; muon Seeded, Total 12, 1 hold", info, err)
	}

	rdb.HSet(ctx, invKeyOf(ev, ttB), "1", "bad")
	if _, err := gate.Stock(ctx, ev, []string{ttB}); err == nil {
		t.Error("ton kho khong phai so phai bao loi")
	}
	if _, err := gate.Stock(cancelledCtx(), ev, []string{ttA}); err == nil {
		t.Error("ctx da huy phai bao loi")
	}
}

func TestGate_SetSaleState_DatVaGoCo(t *testing.T) {
	gate, rdb := setupTestGate(t)
	ctx := context.Background()
	ev := uuid.NewString()
	flag := func(f string) (string, bool) {
		v, err := rdb.HGet(ctx, metaKeyOf(ev), f).Result()
		return v, err != redis.Nil
	}

	if err := gate.SetSaleState(ctx, ev, port.SaleState{SoldOut: true, StockZero: true}); err != nil {
		t.Fatal(err)
	}
	if v, ok := flag("sold_out"); !ok || v != "1" {
		t.Errorf("sold_out = %q, %v", v, ok)
	}
	if v, ok := flag("stock_zero"); !ok || v != "1" {
		t.Errorf("stock_zero = %q, %v", v, ok)
	}

	// Chi con kho 0 (con hold): go sold_out, giu stock_zero; khong dung toi truong khac trong meta.
	rdb.HSet(ctx, metaKeyOf(ev), "sale_start_ms", 123)
	if err := gate.SetSaleState(ctx, ev, port.SaleState{StockZero: true}); err != nil {
		t.Fatal(err)
	}
	if _, ok := flag("sold_out"); ok {
		t.Error("sold_out phai bi go")
	}
	if v, ok := flag("stock_zero"); !ok || v != "1" {
		t.Errorf("stock_zero = %q, %v", v, ok)
	}
	if v, _ := flag("sale_start_ms"); v != "123" {
		t.Errorf("sale_start_ms bi anh huong: %q", v)
	}

	if err := gate.SetSaleState(ctx, ev, port.SaleState{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := flag("stock_zero"); ok {
		t.Error("stock_zero phai bi go")
	}
	if err := gate.SetSaleState(cancelledCtx(), ev, port.SaleState{SoldOut: true}); err == nil {
		t.Error("ctx da huy phai bao loi")
	}
}

func TestNewGate_RedisKhongKetNoiBaoLoi(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1, DialTimeout: 200 * time.Millisecond})
	t.Cleanup(func() { _ = rdb.Close() })
	if g, err := redisadapter.NewGate(context.Background(), rdb); err == nil || g != nil {
		t.Errorf("NewGate = %v, %v; muon loi khi Redis khong ket noi duoc", g, err)
	}
}

func TestPublishActiveEvents_LoiGhiVaT0HongDuocTongHop(t *testing.T) {
	gate, rdb := setupTestGate(t)
	ctx := context.Background()
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

	// ctx da huy: moi buoc ghi deu loi, loi duoc gop lai (khong nuot).
	err := gate.PublishActiveEvents(cancelledCtx(), []port.SellableEvent{
		{ID: uuid.NewString(), SaleStartAt: now.Add(time.Hour)},
	}, now)
	if err == nil {
		t.Error("ctx da huy phai bao loi")
	}

	// sale_start_ms hong (khong phai so): loi doc duoc bao, khong ghi de.
	ev := uuid.NewString()
	rdb.HSet(ctx, metaKeyOf(ev), "sale_start_ms", "not-a-number")
	if err := gate.PublishActiveEvents(ctx, []port.SellableEvent{{ID: ev, SaleStartAt: now.Add(time.Hour)}}, now); err == nil {
		t.Error("sale_start_ms hong phai bao loi")
	}
	if v := rdb.HGet(ctx, metaKeyOf(ev), "sale_start_ms").Val(); v != "not-a-number" {
		t.Errorf("gia tri hong bi ghi de: %q", v)
	}

	// T0 dang luu bang T0 moi: khong ghi lai.
	ev2 := uuid.NewString()
	t0 := now.Add(time.Hour)
	rdb.HSet(ctx, metaKeyOf(ev2), "sale_start_ms", t0.UnixMilli())
	if err := gate.PublishActiveEvents(ctx, []port.SellableEvent{{ID: ev2, SaleStartAt: t0}}, now); err != nil {
		t.Fatal(err)
	}
	if v := rdb.HGet(ctx, metaKeyOf(ev2), "sale_start_ms").Val(); v != fmt.Sprint(t0.UnixMilli()) {
		t.Errorf("T0 = %q", v)
	}
}
