//go:build integration

package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventflow/eventflow/libs/go/testx"
)

func TestMain(m *testing.M) {
	if os.Getenv("TESTCONTAINERS_RYUK_DISABLED") == "" {
		_ = os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true")
	}
	code := m.Run()
	testx.Shutdown()
	os.Exit(code)
}

func integrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testx.Postgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestTichHop_Directory_Lookup(t *testing.T) {
	ctx := context.Background()
	pool := integrationPool(t)
	dir := NewDirectory(pool)

	identity, organizer, event := uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{identity, organizer} {
		if _, err := pool.Exec(ctx, `INSERT INTO identities (id, email, password_hash, role) VALUES ($1, $2, 'x', 'organizer')`,
			id, id.String()+"@notif.local"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO events (id, organizer_id, slug, title, starts_at, sale_start_at)
		VALUES ($1, $2, $3, 'Dem nhac Rock', now() + interval '3 days', now() + interval '1 day')`,
		event, organizer, "notif-"+event.String()[:8]); err != nil {
		t.Fatal(err)
	}
	// Identity chi dang ky bang so dien thoai: email NULL phai thanh chuoi rong, khong loi Scan.
	phoneOnly := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO identities (id, password_hash, role) VALUES ($1, 'x', 'buyer')`, phoneOnly); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name            string
		identity, event string
		wantEmail       string
		wantTitle       string
	}{
		{"co ca email va ten su kien", identity.String(), event.String(), identity.String() + "@notif.local", "Dem nhac Rock"},
		{"su kien khong ton tai: tieu de rong", identity.String(), uuid.NewString(), identity.String() + "@notif.local", ""},
		{"event_id sai dinh dang: van co email", identity.String(), "khong-phai-uuid", identity.String() + "@notif.local", ""},
		{"identity khong co email", phoneOnly.String(), event.String(), "", "Dem nhac Rock"},
		{"identity khong ton tai: nguoi nhan rong", uuid.NewString(), event.String(), "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := dir.Lookup(ctx, c.identity, c.event)
			if err != nil {
				t.Fatal(err)
			}
			if r.Email != c.wantEmail || r.EventTitle != c.wantTitle {
				t.Fatalf("Lookup = %+v, muon email=%q title=%q", r, c.wantEmail, c.wantTitle)
			}
		})
	}
}

func TestTichHop_Directory_LoiDBLaLoiTamThoi(t *testing.T) {
	pool := integrationPool(t)
	pool.Close()
	_, err := NewDirectory(pool).Lookup(context.Background(), uuid.NewString(), uuid.NewString())
	if err == nil {
		t.Fatal("DB dong phai tra loi de consumer retry, khong duoc nuot thanh 'khong tim thay'")
	}
}
