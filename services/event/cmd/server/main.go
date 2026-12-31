// Command server la diem vao cua event-svc.
//
// Hien thuc theo specs EV-117, EV-118, EV-119.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/libs/go/idem"
	"github.com/eventflow/eventflow/libs/go/mq"
	"github.com/eventflow/eventflow/libs/go/otelx"
	adapterHTTP "github.com/eventflow/eventflow/services/event/internal/adapter/http"
	"github.com/eventflow/eventflow/services/event/internal/adapter/media"
	"github.com/eventflow/eventflow/services/event/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/worker"
	_ "github.com/lib/pq"
	amqp "github.com/rabbitmq/amqp091-go"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://eventflow:eventflow@localhost:5432/eventflow?sslmode=disable"
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Error("failed to open database", "err", err)
	} else {
		db.SetMaxOpenConns(50)
		db.SetMaxIdleConns(10)
		db.SetConnMaxLifetime(5 * time.Minute)
	}

	// BR-E2: khoang toi thieu giua luc duyet va T0. Mac dinh 30 phut; moi truong demo ha xuong de
	// duyet va mo ban trong vai phut.
	if raw := os.Getenv("MIN_SALE_LEAD_SECONDS"); raw != "" {
		n, perr := strconv.Atoi(raw)
		if perr != nil || n < 0 {
			log.Error("MIN_SALE_LEAD_SECONDS phai la so nguyen >= 0", "value", raw)
			os.Exit(1)
		}
		domain.SetMinSaleLead(time.Duration(n) * time.Second)
		if domain.MinSaleLead() < domain.DefaultMinSaleLead {
			log.Warn("BR-E2 dang ngan hon mac dinh: chi dung cho demo/local", "min_sale_lead", domain.MinSaleLead().String())
		}
	}

	repo := postgres.NewEventRepository(db)
	modRepo := postgres.NewModerationRepository(db)
	auditRepo := postgres.NewAuditLogRepository(db)
	prewarmRepo := postgres.NewPrewarmRepository(db)
	reportRepo := postgres.NewReportRepository(db)

	createUC := app.NewCreateEventUseCase(repo)
	updateUC := app.NewUpdateEventUseCase(repo)
	tiersUC := app.NewManageTiersUseCase(repo)
	transitionUC := app.NewTransitionStateUseCase(repo)
	getUC := app.NewGetEventUseCase(repo)
	prewarmUC := app.NewGetPrewarmScheduleUseCase(prewarmRepo)
	reportUC := app.NewSaleReportUseCase(repo, reportRepo, auditRepo)
	mediaStorage := media.NewCDNObjectStorage(os.Getenv("CDN_BASE_URL"), os.Getenv("S3_PRESIGN_ENDPOINT"), []byte(os.Getenv("MEDIA_SIGNING_SECRET")))
	mediaResizer := media.NewStdImageResizer()
	uploadImageUC := app.NewUploadEventImageUseCase(repo, mediaStorage, mediaResizer)
	presignImageUC := app.NewPresignEventImageUseCase(repo, mediaStorage)

	aiVerdictUC := app.NewHandleAiVerdictUseCase(repo, modRepo, auditRepo)
	modQueueUC := app.NewListModerationQueueUseCase(repo, modRepo)
	modActionUC := app.NewModeratorActionUseCase(repo, modRepo, auditRepo)

	handler := adapterHTTP.NewEventHandler(createUC, updateUC, tiersUC, transitionUC, getUC).
		WithModeration(aiVerdictUC, modQueueUC, modActionUC).
		WithPrewarm(prewarmUC).
		WithReport(reportUC).
		WithMedia(uploadImageUC, presignImageUC).
		WithAudit(auditRepo).
		WithReadiness(func(ctx context.Context) error {
			if db == nil {
				return errors.New("chua co ket noi database")
			}
			return db.PingContext(ctx)
		})
	// EV-128 / BR-O5: event-service dung lib/pq (noi thang Postgres :5432), dung idem.NewSQLStore.
	// Neu db == nil, handler van fail-closed 503 tren cac route POST/PUT ghi du lieu.
	if db != nil {
		handler.WithIdempotency(idem.NewSQLStore(db), log)
	}
	router := adapterHTTP.NewRouter(handler)

	// EV-103: noi tiep traceparent do gateway chuyen toi; OTEL_EXPORTER_OTLP_ENDPOINT trong thi khong xuat di dau.
	shutdownTrace, err := otelx.Init(context.Background(), "event")
	if err != nil {
		log.Error("khoi tao trace that bai", "err", err)
		os.Exit(1)
	}

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8084"
	}

	server := &http.Server{
		Addr:         addr,
		Handler:      httpx.Chain(router, otelx.HTTP("event")),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Info("event service dang lang nghe", "addr", addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server loi", "err", err)
			os.Exit(1)
		}
	}()

	// EV-120: relay outbox -> RabbitMQ (job kiem duyet AI). Khong co RABBITMQ_URL thi job van
	// nam an toan trong outbox_events, chi chua duoc phat -- canh bao to de khong ai tuong
	// kiem duyet dang chay.
	stopRelay := func() {}
	if rabbitURL := os.Getenv("RABBITMQ_URL"); rabbitURL != "" && db != nil {
		stopRelay, err = startOutboxRelay(db, rabbitURL, log)
		if err != nil {
			log.Error("khoi dong outbox relay that bai", "err", err)
			os.Exit(1)
		}
	} else {
		log.Warn("RABBITMQ_URL trong: job kiem duyet AI se nam trong outbox_events, KHONG duoc phat")
	}

	// EV-118: mo ban dung T0 (SCHEDULED -> ON_SALE), khong can Ops goi /publish.
	openerCtx, stopOpener := context.WithCancel(context.Background())
	if db != nil {
		go func() {
			_ = worker.NewSaleOpener(postgres.NewSaleScheduleRepository(db), time.Second, log).Run(openerCtx)
		}()
	}

	<-stop
	log.Info("dang tat event service...")
	stopOpener()
	stopRelay()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Error("loi khi tat server", "err", err)
	}
	if db != nil {
		_ = db.Close()
	}
	_ = shutdownTrace(ctx)
	log.Info("event service da tat an toan")
}

// startOutboxRelay ket noi RabbitMQ, khai bao topology AI va chay relay trong goroutine.
// Tra ve ham dung: huy relay, cho no thoat, roi dong ket noi.
func startOutboxRelay(db *sql.DB, rabbitURL string, log *slog.Logger) (func(), error) {
	conn, err := amqp.Dial(rabbitURL)
	if err != nil {
		return nil, fmt.Errorf("ket noi rabbitmq: %w", err)
	}
	fail := func(err error) (func(), error) {
		_ = conn.Close()
		return nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		return fail(fmt.Errorf("mo kenh rabbitmq: %w", err))
	}
	// Topology AI do code Go khai bao (nguon chuan, EVF-7); idempotent voi ai-worker.
	// EventTopology: exchange event.events + sink cho event.cancelled (EV-154). Thieu exchange
	// thi publish loi va relay dung o dong do, chan ca job AI phia sau.
	if err := mq.Declare(ch, mq.Merge(mq.AITopology(), mq.EventTopology())); err != nil {
		return fail(fmt.Errorf("khai bao topology AI/event: %w", err))
	}
	pub, err := mq.NewPublisher(ch)
	if err != nil {
		return fail(fmt.Errorf("tao publisher: %w", err))
	}
	relay, err := worker.NewOutboxRelay(db, pub, worker.DefaultRoutes(), worker.DefaultOutboxRelayConfig(), log)
	if err != nil {
		return fail(fmt.Errorf("cau hinh outbox relay: %w", err))
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = relay.Run(ctx)
	}()
	log.Info("outbox relay dang chay", "aggregate_type", app.OutboxAggregateEvent)
	return func() {
		cancel()
		<-done
		_ = conn.Close()
	}, nil
}
