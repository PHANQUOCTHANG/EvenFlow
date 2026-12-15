// Command server phuc vu antibot-svc (E8: R1-R7, Turnstile, bot_decisions).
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

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/libs/go/otelx"
	httpadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/http"
	metricsadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/metrics"
	postgresadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/postgres"
	redisadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/redis"
	"github.com/eventflow/eventflow/services/antibot/internal/adapter/turnstile"
	"github.com/eventflow/eventflow/services/antibot/internal/app"
	"github.com/eventflow/eventflow/services/antibot/internal/config"
	abport "github.com/eventflow/eventflow/services/antibot/internal/port"
)

func main() {
	log := slog.New(otelx.LogHandler(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	if err := run(log); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("antibot server dung bat thuong", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.LoadFromEnv(os.Getenv)
	if err != nil {
		return err
	}

	shutdownTrace, err := otelx.Init(ctx, "antibot")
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

	var features abport.FeatureStore
	var rdb *redis.Client
	if cfg.RedisAddr != "" {
		rdb = redis.NewClient(&redis.Options{
			Addr:         cfg.RedisAddr,
			PoolSize:     256,
			MinIdleConns: 32,
			ReadTimeout:  100 * time.Millisecond,
			WriteTimeout: 100 * time.Millisecond,
		})
		defer func() { _ = rdb.Close() }()
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Warn("khong ket noi duoc redis, chay voi tin hieu request don thuan", "err", err)
		} else {
			features = redisadapter.NewFeatureStore(rdb)
		}
	}

	var repo abport.DecisionRepository
	var pool *pgxpool.Pool
	if cfg.DatabaseURL != "" {
		pool, err = pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Warn("khong ket noi duoc postgres, khong luu bot_decisions", "err", err)
		} else {
			defer pool.Close()
			repo = postgresadapter.NewDecisionRepo(pool)
		}
	}

	prom := metricsadapter.New(prometheus.DefaultRegisterer)
	tv := turnstile.NewVerifier(cfg.TurnstileSecret, cfg.TurnstileMock, cfg.TurnstileURL, cfg.TurnstileTimeout)
	evalUC := app.NewEvaluateJoin(features, tv, repo, cfg.Mode, cfg.Thresholds, log).WithMetrics(prom)
	var manageUC *app.ManageDecisions
	if repo != nil {
		manageUC = app.NewManageDecisions(repo, features)
	}

	mux := http.NewServeMux()
	httpadapter.NewHandler(evalUC, manageUC, log).Routes(mux)
	mux.Handle("GET /metrics", otelx.MetricsHandler())
	httpx.Health(mux, func(ctx context.Context) error {
		if rdb != nil {
			return rdb.Ping(ctx).Err()
		}
		return nil
	})

	srv := httpx.NewServer(cfg.HTTPAddr,
		httpx.Chain(mux, httpx.RequestID(), otelx.HTTP("antibot"), httpx.AccessLog(log), httpx.Recover(log)))
	log.Info("antibot dang lang nghe", "addr", srv.Addr, "mode", cfg.Mode)
	return httpx.Run(ctx, srv, 10*time.Second)
}
