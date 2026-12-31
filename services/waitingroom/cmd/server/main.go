// Command server phuc vu API phong cho.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/libs/go/authx"
	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/libs/go/loadsignal"
	"github.com/eventflow/eventflow/libs/go/otelx"
	antibotadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/antibot"
	httpadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/http"
	postgresadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/postgres"
	redisadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/redis"
	"github.com/eventflow/eventflow/services/waitingroom/internal/app"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

func main() {
	log := slog.New(otelx.LogHandler(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	if err := run(log); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server dung bat thuong", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTrace, err := otelx.Init(ctx, "waitingroom")
	if err != nil {
		return err
	}
	defer func() {
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTrace(sh); err != nil {
			log.Warn("tat trace loi", "err", err)
		}
	}()

	rdb := redis.NewClient(&redis.Options{
		Addr: env("REDIS_ADDR", "localhost:6379"),
		// Pool phai du rong cho dinh tai: moi request la mot lenh Lua ngan, nen
		// nut co chai thuong la so ket noi chu khong phai bang thong.
		PoolSize:     512,
		MinIdleConns: 64,
		ReadTimeout:  200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond,
	})
	defer func() {
		if err := rdb.Close(); err != nil {
			log.Warn("dong redis client loi", "err", err)
		}
	}()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return err
	}

	queue, err := redisadapter.NewQueue(ctx, rdb, 24*time.Hour)
	if err != nil {
		return err
	}

	// EV-137: queue token ky HMAC. Production thieu secret thi khong khoi dong.
	queueSecret, devSecret, err := authx.QueueTokenSecretFromEnv()
	if err != nil {
		return err
	}
	if devSecret {
		log.Warn("QUEUE_TOKEN_SECRET chua dat, dang dung secret mac dinh cho dev")
	}
	// QUEUE_REQUIRE_DEVICE=false cho phep join khi phien chua gan thiet bi (chi dev / k6).
	requireDevice := env("QUEUE_REQUIRE_DEVICE", "true") != "false"

	var bots httpadapter.BotGuard
	if abURL := env("ANTIBOT_URL", ""); abURL != "" {
		bots = antibotadapter.NewClient(abURL, 100*time.Millisecond)
		log.Info("antibot da bat", "url", abURL)
	}

	// Ops API (EVF-60, EVF-117) va Waitlist (EVF-59, BR-Q6). Postgres dung chung mot pool luoi:
	// thieu / hong DATABASE_URL thi lenh ghi de va waitlist fail-closed 503, con doc trang thai,
	// duong mua ve va readiness van chay (AC-12).
	auditor, waitlistRepo, closePG := postgresadapter.NewAuditAndWaitlistFromEnv(ctx, os.Getenv, log)
	defer closePG()

	st := store{queue}
	h := httpadapter.New(st, bots, log).
		WithQueueTokens(queueSecret, requireDevice).
		WithHeartbeater(st).
		WithWaitlist(app.NewWaitlistService(queue, waitlistRepo))

	checkout := redisadapter.NewLoadSignalCheckout(loadsignal.NewReader(rdb, loadsignal.DefaultKey, 3*time.Second))
	ops := httpadapter.NewOpsHandler(redisadapter.NewOpsReader(rdb, checkout), app.NewOpsOverride(queue, auditor, log), log)

	mux := http.NewServeMux()
	h.Routes(mux)
	ops.Routes(mux)
	// Cong khai tren cong dich vu: gateway KHONG duoc route /metrics ra ngoai.
	mux.Handle("GET /metrics", otelx.MetricsHandler())
	// Readiness tach rieng khoi liveness: pod mat Redis thi phai bi rut khoi load
	// balancer, nhung KHONG nen bi giet va khoi dong lai giua dot mo ban.
	httpx.Health(mux, func(ctx context.Context) error { return rdb.Ping(ctx).Err() })

	// Khong dat WriteTimeout: /queue/stream la SSE, ket noi song rat lau.
	srv := httpx.NewServer(env("HTTP_ADDR", ":8081"),
		httpx.Chain(mux, httpx.RequestID(), otelx.HTTP("waitingroom"), httpx.AccessLog(log), httpx.Recover(log)))

	log.Info("waitingroom dang lang nghe", "addr", srv.Addr)
	return httpx.Run(ctx, srv, 20*time.Second)
}

// store noi kieu tra ve cua adapter Redis voi interface ma handler mong doi.
type store struct{ q *redisadapter.Queue }

func (s store) Join(ctx context.Context, eventID, identityID, token string) (httpadapter.JoinResult, error) {
	r, err := s.q.Join(ctx, eventID, identityID, token)
	if err != nil {
		return httpadapter.JoinResult{}, err
	}
	return httpadapter.JoinResult{State: r.State, Token: r.Token, Rank: r.Rank, IsNew: r.IsNew}, nil
}

func (s store) JoinWithLane(ctx context.Context, eventID, identityID, token string, slowLane bool) (httpadapter.JoinResult, error) {
	r, err := s.q.JoinWithLane(ctx, eventID, identityID, token, slowLane)
	if err != nil {
		return httpadapter.JoinResult{}, err
	}
	return httpadapter.JoinResult{State: r.State, Token: r.Token, Rank: r.Rank, IsNew: r.IsNew}, nil
}

func (s store) Status(ctx context.Context, eventID, token string) (domain.Position, error) {
	return s.q.Status(ctx, eventID, token)
}

func (s store) Heartbeat(ctx context.Context, eventID, token string) (httpadapter.HeartbeatResult, error) {
	r, err := s.q.Heartbeat(ctx, eventID, token)
	if err != nil {
		return httpadapter.HeartbeatResult{}, err
	}
	return httpadapter.HeartbeatResult{
		State:           r.State,
		Rank:            r.Rank,
		GraceDeadlineMs: r.GraceDeadlineMs,
		HeartbeatMs:     domain.HeartbeatInterval.Milliseconds(),
	}, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
