//go:build integration

package postgresadapter_test

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventflow/eventflow/libs/go/testx"
	postgresadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testx.Shutdown()
	os.Exit(code)
}

func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testx.Postgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func at(min int) time.Time { return time.Date(2026, 12, 1, 10, min, 0, 0, time.UTC) }

// Luu roi doc lai giu nguyen moi truong giai thich duoc (BR-B1): ai, o dau, diem, hanh dong, luat.
func TestTichHop_DecisionRepo_LuuVaDocLai(t *testing.T) {
	pool := openPool(t)
	repo := postgresadapter.NewDecisionRepo(pool)
	ctx := context.Background()
	ev, idn := uuid.NewString(), uuid.NewString()

	in := domain.Decision{
		EventID: ev, IdentityID: idn, DeviceFP: "fp-1", IP: "203.0.113.7",
		Score: 0.85, Action: domain.ActionSlowLane, FiredRules: []string{"R4", "R6"}, CreatedAt: at(0),
	}
	if err := repo.Save(ctx, in); err != nil {
		t.Fatal(err)
	}
	got, err := repo.ListByEvent(ctx, ev, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("ListByEvent: %v, %d dong", err, len(got))
	}
	d := got[0]
	if d.ID == 0 || d.EventID != ev || d.IdentityID != idn || d.DeviceFP != "fp-1" || d.IP != "203.0.113.7" ||
		d.Score != 0.85 || d.Action != domain.ActionSlowLane || !slices.Equal(d.FiredRules, []string{"R4", "R6"}) ||
		!d.CreatedAt.Equal(at(0)) {
		t.Fatalf("doc lai = %+v", d)
	}
}

// IPv6 luu va doc lai dang chuan (host() khong kem /128).
func TestTichHop_DecisionRepo_IPv6(t *testing.T) {
	pool := openPool(t)
	repo := postgresadapter.NewDecisionRepo(pool)
	ctx := context.Background()
	ev := uuid.NewString()

	if err := repo.Save(ctx, domain.Decision{EventID: ev, IdentityID: uuid.NewString(), IP: "2001:db8::1",
		Score: 0.4, Action: domain.ActionChallenge, CreatedAt: at(0)}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.ListByEvent(ctx, ev, 10)
	if err != nil || len(got) != 1 || got[0].IP != "2001:db8::1" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

// Truong tuy chon rong / IP hong / fired_rules nil khong lam hong lan ghi: luu NULL va '{}'.
// Dong MANUAL_UNBLOCK cua tang app chinh la dang nay (khong co device, IP).
func TestTichHop_DecisionRepo_TruongTuyChonRong(t *testing.T) {
	pool := openPool(t)
	repo := postgresadapter.NewDecisionRepo(pool)
	ctx := context.Background()
	ev := uuid.NewString()

	if err := repo.Save(ctx, domain.Decision{EventID: ev, IdentityID: uuid.NewString(), IP: "khong-phai-ip",
		Score: 0, Action: domain.ActionAllow, FiredRules: nil, CreatedAt: at(0)}); err != nil {
		t.Fatalf("Save voi IP hong + rules nil: %v", err)
	}

	var ipNull, fpNull bool
	var rules []string
	if err := pool.QueryRow(ctx,
		`SELECT ip IS NULL, device_fp IS NULL, fired_rules FROM bot_decisions WHERE event_id = $1`, ev,
	).Scan(&ipNull, &fpNull, &rules); err != nil {
		t.Fatal(err)
	}
	if !ipNull || !fpNull || rules == nil || len(rules) != 0 {
		t.Fatalf("ip null=%v fp null=%v rules=%#v, muon NULL/NULL/{}", ipNull, fpNull, rules)
	}

	got, err := repo.ListByEvent(ctx, ev, 10)
	if err != nil || len(got) != 1 || got[0].IP != "" || got[0].DeviceFP != "" || len(got[0].FiredRules) != 0 {
		t.Fatalf("doc lai = %+v err=%v", got, err)
	}
}

// Khong co event_id / identity_id thi luu NULL (khong vo cast ::uuid tu chuoi rong).
func TestTichHop_DecisionRepo_KhongCoEventHayIdentity(t *testing.T) {
	pool := openPool(t)
	repo := postgresadapter.NewDecisionRepo(pool)
	ctx := context.Background()
	fp := uuid.NewString()

	if err := repo.Save(ctx, domain.Decision{DeviceFP: fp, Score: 0.3, Action: domain.ActionChallenge, CreatedAt: at(0)}); err != nil {
		t.Fatalf("Save khong event/identity: %v", err)
	}
	var evNull, idNull bool
	if err := pool.QueryRow(ctx,
		`SELECT event_id IS NULL, identity_id IS NULL FROM bot_decisions WHERE device_fp = $1`, fp,
	).Scan(&evNull, &idNull); err != nil {
		t.Fatal(err)
	}
	if !evNull || !idNull {
		t.Fatalf("event null=%v identity null=%v, muon ca hai NULL", evNull, idNull)
	}
}

// Rang buoc CHECK cua bang chan hanh dong ngoai 4 tang; event_id khong phai UUID cung bi chan.
func TestTichHop_DecisionRepo_DuLieuSaiBiTuChoi(t *testing.T) {
	pool := openPool(t)
	repo := postgresadapter.NewDecisionRepo(pool)
	ctx := context.Background()

	if err := repo.Save(ctx, domain.Decision{EventID: uuid.NewString(), Action: "BAN_FOREVER", CreatedAt: at(0)}); err == nil {
		t.Fatal("action ngoai 4 tang ma van luu duoc")
	}
	if err := repo.Save(ctx, domain.Decision{EventID: "ev-khong-phai-uuid", Action: domain.ActionAllow, CreatedAt: at(0)}); err == nil {
		t.Fatal("event_id khong phai UUID ma van luu duoc")
	}
}

// Loc dung su kien, moi nhat truoc, ton trong limit.
func TestTichHop_DecisionRepo_LocSapXepVaGioiHan(t *testing.T) {
	pool := openPool(t)
	repo := postgresadapter.NewDecisionRepo(pool)
	ctx := context.Background()
	evA, evB := uuid.NewString(), uuid.NewString()

	for _, m := range []int{1, 3, 2} {
		if err := repo.Save(ctx, domain.Decision{EventID: evA, IdentityID: uuid.NewString(), Score: 0.9,
			Action: domain.ActionBlock, FiredRules: []string{"R4"}, CreatedAt: at(m)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.Save(ctx, domain.Decision{EventID: evB, IdentityID: uuid.NewString(), Score: 0.9,
		Action: domain.ActionBlock, CreatedAt: at(9)}); err != nil {
		t.Fatal(err)
	}

	got, err := repo.ListByEvent(ctx, evA, 10)
	if err != nil || len(got) != 3 {
		t.Fatalf("evA: %d dong err=%v, muon 3", len(got), err)
	}
	for i, want := range []time.Time{at(3), at(2), at(1)} {
		if got[i].EventID != evA || !got[i].CreatedAt.Equal(want) {
			t.Fatalf("dong %d = %s @ %v, muon evA @ %v", i, got[i].EventID, got[i].CreatedAt, want)
		}
	}

	if got, err := repo.ListByEvent(ctx, evA, 2); err != nil || len(got) != 2 || !got[0].CreatedAt.Equal(at(3)) {
		t.Fatalf("limit 2: %+v err=%v", got, err)
	}

	if got, err := repo.ListByEvent(ctx, uuid.NewString(), 10); err != nil || len(got) != 0 {
		t.Fatalf("su kien khong co quyet dinh: %+v err=%v", got, err)
	}
}

// event_id rong = xem moi su kien (man hinh Ops tong); van moi nhat truoc va ton trong limit.
func TestTichHop_DecisionRepo_KhongLocSuKien(t *testing.T) {
	pool := openPool(t)
	repo := postgresadapter.NewDecisionRepo(pool)
	ctx := context.Background()
	future := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	evA, evB := uuid.NewString(), uuid.NewString()

	for i, ev := range []string{evA, evB} {
		if err := repo.Save(ctx, domain.Decision{EventID: ev, IdentityID: uuid.NewString(), Score: 0.5,
			Action: domain.ActionChallenge, CreatedAt: future.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.ListByEvent(ctx, "", 2)
	if err != nil || len(got) != 2 {
		t.Fatalf("%d dong err=%v, muon 2", len(got), err)
	}
	if got[0].EventID != evB || got[1].EventID != evA {
		t.Fatalf("thu tu = %s, %s; muon evB (moi hon) roi evA", got[0].EventID, got[1].EventID)
	}
}

func TestTichHop_DecisionRepo_PoolDongThiLoi(t *testing.T) {
	pool := openPool(t)
	repo := postgresadapter.NewDecisionRepo(pool)
	pool.Close()
	if err := repo.Save(context.Background(), domain.Decision{Action: domain.ActionAllow, CreatedAt: at(0)}); err == nil {
		t.Fatal("pool da dong ma Save khong loi")
	}
	if _, err := repo.ListByEvent(context.Background(), "", 10); err == nil {
		t.Fatal("pool da dong ma ListByEvent khong loi")
	}
}
