//go:build integration

// Package waitlist kiem luong dang ky waitlist (EVF-59 / EV-146, BR-Q6) voi Redis va Postgres that.
package waitlist

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/libs/go/testx"
	httpadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/http"
	postgresadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/postgres"
	redisadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/redis"
	"github.com/eventflow/eventflow/services/waitingroom/internal/app"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

func newUUID(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

type noopQueueStore struct{}

func (noopQueueStore) Join(context.Context, string, string, string) (httpadapter.JoinResult, error) {
	return httpadapter.JoinResult{}, nil
}
func (noopQueueStore) Status(context.Context, string, string) (domain.Position, error) {
	return domain.Position{}, nil
}

type waitlistBody struct {
	EventID       string `json:"event_id"`
	Status        string `json:"status"`
	AlreadyJoined bool   `json:"already_joined"`
	JoinedAt      string `json:"joined_at"`
	Type          string `json:"type"`
}

func seedEventAndIdentity(t *testing.T, ctx context.Context, pool *pgxpool.Pool, evID, idID string) {
	t.Helper()
	if _, err := pool.Exec(ctx,
		`INSERT INTO identities (id, email, password_hash, role, otp_verified_at)
		 VALUES ($1, $2, 'hash', 'buyer', now())`,
		idID, idID+"@test.local"); err != nil {
		t.Fatalf("seed identity: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO events (id, organizer_id, slug, title, venue, status, starts_at, sale_start_at, sale_end_at)
		 VALUES ($1, $2, $3, 'Waitlist Test', 'HCMC', 'SOLD_OUT', now() + interval '1 day', now() - interval '1 hour', now() + interval '12 hours')`,
		evID, idID, "wl-"+evID); err != nil {
		t.Fatalf("seed event: %v", err)
	}
}

func postWaitlist(mux *http.ServeMux, evID, idID string) (int, waitlistBody) {
	req := httptest.NewRequest(http.MethodPost, "/v1/events/"+evID+"/queue/waitlist", nil)
	req.Header.Set("X-Identity-Id", idID)
	req.Header.Set("X-Identity-Role", "buyer")
	req.Header.Set("X-Identity-Verified", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var b waitlistBody
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	return rec.Code, b
}

func TestTichHop_Waitlist_LifecycleAndConcurrency(t *testing.T) {
	ctx := context.Background()
	dsn := testx.Postgres(t)
	rdb := redis.NewClient(&redis.Options{Addr: testx.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })

	q, err := redisadapter.NewQueue(ctx, rdb, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	_, repo, closePG := postgresadapter.NewAuditAndWaitlistFromEnv(ctx, func(k string) string {
		if k == "DATABASE_URL" {
			return dsn
		}
		return ""
	}, log)
	t.Cleanup(closePG)

	mux := http.NewServeMux()
	httpadapter.New(noopQueueStore{}, nil, log).
		WithWaitlist(app.NewWaitlistService(q, repo)).
		Routes(mux)

	evID := newUUID(t)
	idID := newUUID(t)
	seedEventAndIdentity(t, ctx, pool, evID, idID)

	metaKey := "wr:{" + evID + "}:meta"

	// 1. Chua sold_out (ke ca khi stock_zero = 1) -> 409, khong ghi DB.
	rdb.HSet(ctx, metaKey, "stock_zero", "1")
	if code, body := postWaitlist(mux, evID, idID); code != http.StatusConflict || body.Type != httpadapter.ProblemNotSoldOut {
		t.Fatalf("stock_zero khong phai sold_out: code=%d body=%+v", code, body)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM waitlist_entries WHERE event_id = $1`, evID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rows = %d, muon 0", count)
	}

	// 2. Dat co sold_out = 1 -> goi 10 goroutine dong thoi: chi 1 lan 201, 9 lan 200, dung 1 dong DB.
	if err := q.MarkSoldOut(ctx, evID); err != nil {
		t.Fatal(err)
	}
	const n = 10
	type result struct {
		code int
		body waitlistBody
	}
	results := make([]result, n)
	var wg sync.WaitGroup
	wg.Add(n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		go func(idx int) {
			defer wg.Done()
			<-start
			c, b := postWaitlist(mux, evID, idID)
			results[idx] = result{c, b}
		}(i)
	}
	close(start)
	wg.Wait()

	var created, existed int
	var firstJoinedAt string
	for _, r := range results {
		switch r.code {
		case http.StatusCreated:
			created++
			if r.body.AlreadyJoined {
				t.Fatalf("201 nhung already_joined = true: %+v", r.body)
			}
		case http.StatusOK:
			existed++
			if !r.body.AlreadyJoined {
				t.Fatalf("200 nhung already_joined = false: %+v", r.body)
			}
		default:
			t.Fatalf("unexpected code %d body=%+v", r.code, r.body)
		}
		if r.body.EventID != evID || r.body.Status != domain.WaitlistStatusJoined {
			t.Fatalf("body sai: %+v", r.body)
		}
		if firstJoinedAt == "" {
			firstJoinedAt = r.body.JoinedAt
		} else if r.body.JoinedAt != firstJoinedAt {
			t.Fatalf("joined_at lech: %s vs %s", r.body.JoinedAt, firstJoinedAt)
		}
	}
	if created != 1 || existed != n-1 {
		t.Fatalf("created=%d existed=%d, muon 1 va %d", created, existed, n-1)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM waitlist_entries WHERE event_id = $1 AND identity_id = $2`, evID, idID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("rows = %d, muon 1", count)
	}
}

func TestTichHop_Waitlist_MissingDBURLFailsClosed(t *testing.T) {
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: testx.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	q, err := redisadapter.NewQueue(ctx, rdb, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	_, repo, closePG := postgresadapter.NewAuditAndWaitlistFromEnv(ctx, func(string) string { return "" }, log)
	t.Cleanup(closePG)

	mux := http.NewServeMux()
	httpadapter.New(noopQueueStore{}, nil, log).
		WithWaitlist(app.NewWaitlistService(q, repo)).
		Routes(mux)

	evID := newUUID(t)
	if code, body := postWaitlist(mux, evID, newUUID(t)); code != http.StatusServiceUnavailable || body.Type != httpadapter.ProblemWaitlistUnavailable {
		t.Fatalf("thieu DATABASE_URL: code=%d body=%+v", code, body)
	}
}
