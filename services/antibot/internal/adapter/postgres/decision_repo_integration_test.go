//go:build integration

package postgresadapter_test

// EV-205 - DecisionRepo tren Postgres that (testcontainers): quyet dinh anti-bot duoc luu va giai thich duoc (BR-B1).

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventflow/eventflow/libs/go/testx"
	postgresadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

func newRepo(t *testing.T) (*postgresadapter.DecisionRepo, *pgxpool.Pool) {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testx.Postgres(t))
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	return postgresadapter.NewDecisionRepo(pool), pool
}

func TestSave_ThenListByEvent_RoundTrip(t *testing.T) {
	repo, _ := newRepo(t)
	ctx := context.Background()
	ev, id := uuid.NewString(), uuid.NewString()
	at := time.Now().UTC().Truncate(time.Microsecond)
	d := domain.Decision{
		EventID: ev, IdentityID: id, DeviceFP: "fp-1", IP: "203.0.113.9", Score: 0.875,
		Action: domain.Action("BLOCK"), FiredRules: []string{"R1", "R4"}, CreatedAt: at,
	}
	if err := repo.Save(ctx, d); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := repo.ListByEvent(ctx, ev, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("ListByEvent = %+v err=%v", got, err)
	}
	g := got[0]
	if g.ID == 0 || g.EventID != ev || g.IdentityID != id || g.DeviceFP != "fp-1" || g.IP != "203.0.113.9" ||
		g.Score != 0.875 || g.Action != "BLOCK" || len(g.FiredRules) != 2 || g.FiredRules[0] != "R1" || g.FiredRules[1] != "R4" ||
		!g.CreatedAt.Equal(at) {
		t.Errorf("round-trip sai: %+v", g)
	}
}

// Truong tuy chon trong => NULL trong DB va doc lai la chuoi rong; fired_rules nil luu thanh mang rong (cot NOT NULL).
func TestSave_OptionalFieldsEmpty_StoredAsNull(t *testing.T) {
	repo, pool := newRepo(t)
	ctx := context.Background()
	ev := uuid.NewString()
	if err := repo.Save(ctx, domain.Decision{EventID: ev, Score: 0.1, Action: "ALLOW", CreatedAt: time.Now()}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	var nulls int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM bot_decisions WHERE event_id=$1 AND identity_id IS NULL AND device_fp IS NULL
		AND ip IS NULL AND cardinality(fired_rules)=0`, ev).Scan(&nulls); err != nil || nulls != 1 {
		t.Fatalf("mong NULL cho truong rong, nulls=%d err=%v", nulls, err)
	}
	got, err := repo.ListByEvent(ctx, ev, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("ListByEvent = %+v err=%v", got, err)
	}
	if g := got[0]; g.IdentityID != "" || g.DeviceFP != "" || g.IP != "" || len(g.FiredRules) != 0 || g.Action != "ALLOW" {
		t.Errorf("truong rong doc lai sai: %+v", g)
	}
}

// IP khong parse duoc bi bo (luu NULL) thay vi lam hong ban ghi quyet dinh.
func TestSave_InvalidIP_StoredAsNull(t *testing.T) {
	repo, _ := newRepo(t)
	ctx := context.Background()
	ev := uuid.NewString()
	if err := repo.Save(ctx, domain.Decision{EventID: ev, IP: "999.1.1.1", Score: 0.2, Action: "CHALLENGE", CreatedAt: time.Now()}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := repo.ListByEvent(ctx, ev, 10)
	if err != nil || len(got) != 1 || got[0].IP != "" {
		t.Fatalf("got=%+v err=%v, mong IP rong", got, err)
	}
}

// Rang buoc DB: action ngoai 4 gia tri hop le bi tu choi (Save tra loi), khong am tham luu.
func TestSave_RejectsUnknownAction(t *testing.T) {
	repo, _ := newRepo(t)
	ev := uuid.NewString()
	if err := repo.Save(context.Background(), domain.Decision{EventID: ev, Score: 0.5, Action: "MAYBE", CreatedAt: time.Now()}); err == nil {
		t.Fatal("mong loi vi pham CHECK action")
	}
	if got, err := repo.ListByEvent(context.Background(), ev, 10); err != nil || len(got) != 0 {
		t.Errorf("khong duoc luu: %+v err=%v", got, err)
	}
	if err := repo.Save(context.Background(), domain.Decision{EventID: "not-a-uuid", Score: 0.5, Action: "ALLOW", CreatedAt: time.Now()}); err == nil {
		t.Error("event_id sai dinh dang phai tra loi")
	}
}

// ListByEvent: moi nhat truoc, loc theo su kien, gioi han so dong; eventID rong => tat ca su kien.
func TestListByEvent_OrderLimitAndFilter(t *testing.T) {
	repo, pool := newRepo(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM bot_decisions`); err != nil { // DB dung chung giua cac test
		t.Fatal(err)
	}
	evA, evB := uuid.NewString(), uuid.NewString()
	base := time.Now().UTC().Add(-time.Hour)
	for i, ev := range []string{evA, evA, evA, evB} {
		d := domain.Decision{EventID: ev, Score: float64(i) / 10, Action: "ALLOW", FiredRules: []string{"R"}, CreatedAt: base.Add(time.Duration(i) * time.Minute)}
		if err := repo.Save(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.ListByEvent(ctx, evA, 10)
	if err != nil || len(got) != 3 {
		t.Fatalf("evA = %+v err=%v", got, err)
	}
	if !(got[0].Score == 0.2 && got[1].Score == 0.1 && got[2].Score == 0.0) {
		t.Errorf("phai moi nhat truoc, scores = %v %v %v", got[0].Score, got[1].Score, got[2].Score)
	}
	if lim, err := repo.ListByEvent(ctx, evA, 2); err != nil || len(lim) != 2 || lim[0].Score != 0.2 {
		t.Errorf("limit=2: %+v err=%v", lim, err)
	}
	if all, err := repo.ListByEvent(ctx, "", 10); err != nil || len(all) != 4 || all[0].EventID != evB {
		t.Errorf("eventID rong phai tra moi su kien, moi nhat truoc: %+v err=%v", all, err)
	}
	if none, err := repo.ListByEvent(ctx, uuid.NewString(), 10); err != nil || len(none) != 0 {
		t.Errorf("su kien khac phai rong: %+v err=%v", none, err)
	}
	if _, err := repo.ListByEvent(ctx, "not-a-uuid", 10); err == nil {
		t.Error("eventID sai dinh dang phai tra loi")
	}
}
