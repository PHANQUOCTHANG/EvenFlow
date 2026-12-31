package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/eventflow/eventflow/services/payment/internal/app"
)

// CancelledEventLister liet ke su kien da huy con don can hoan (port.PaymentRepository thoa man).
type CancelledEventLister interface {
	ListCancelledEventsWithRefundableOrders(ctx context.Context, limit int) ([]string, error)
}

// UnfulfillableRefunder hoan tien don da thu tien nhung het ve cua su kien dang ban (EV-151).
type UnfulfillableRefunder interface {
	ExecuteUnfulfillable(ctx context.Context, limit int) (app.RefundCancelledEventOutput, error)
}

// RefundSweeperConfig cau hinh sweeper hoan tien.
type RefundSweeperConfig struct {
	Interval  time.Duration
	Events    int // so su kien moi vong
	BatchSize int
	MaxRounds int // so lo toi da cho mot su kien trong mot vong
}

// DefaultRefundSweeperConfig: 2 phut mot vong, 20 su kien, lo 50 don, toi da 20 lo (1.000 don) moi su
// kien moi vong de mot su kien lon khong giu sweeper qua lau.
func DefaultRefundSweeperConfig() RefundSweeperConfig {
	return RefundSweeperConfig{Interval: 2 * time.Minute, Events: 20, BatchSize: refundBatchSize, MaxRounds: 20}
}

// RefundSweeper don phan hoan tien ma consumer event.cancelled khong lam duoc (EV-154):
//   - don thanh toan thanh cong SAU khi su kien da huy (ProcessPaymentSuccessTx dua sang REFUNDING);
//   - don con lai khi consumer het luot thu (message vao payment.dlq);
//   - don tra tien muon cua su kien dang ban ma ve da het (EV-151, bat bang WithUnfulfillable).
//
// Chay song song voi consumer/endpoint Ops la an toan: use case gianh lease theo don truoc khi goi cong.
type RefundSweeper struct {
	lister   CancelledEventLister
	refunder EventRefunder
	cfg      RefundSweeperConfig
	log      *slog.Logger

	unfulfillable UnfulfillableRefunder
}

// NewRefundSweeper tao sweeper; gia tri cau hinh <= 0 lay mac dinh.
func NewRefundSweeper(lister CancelledEventLister, refunder EventRefunder, cfg RefundSweeperConfig, log *slog.Logger) *RefundSweeper {
	def := DefaultRefundSweeperConfig()
	if cfg.Interval <= 0 {
		cfg.Interval = def.Interval
	}
	if cfg.Events <= 0 {
		cfg.Events = def.Events
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = def.BatchSize
	}
	if cfg.MaxRounds <= 0 {
		cfg.MaxRounds = def.MaxRounds
	}
	return &RefundSweeper{lister: lister, refunder: refunder, cfg: cfg, log: log}
}

// WithUnfulfillable bat viec hoan tien don het ve cua su kien dang ban (EV-151).
func (s *RefundSweeper) WithUnfulfillable(r UnfulfillableRefunder) *RefundSweeper {
	s.unfulfillable = r
	return s
}

// Run quet theo nhip cho toi khi ctx bi huy.
func (s *RefundSweeper) Run(ctx context.Context) error {
	t := time.NewTicker(s.cfg.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			s.Sweep(ctx)
		}
	}
}

// Sweep chay mot vong: moi su kien da huy con don can hoan thi hoan theo lo. Loi cua mot su kien chi
// log, khong chan su kien khac; vong sau thu lai.
func (s *RefundSweeper) Sweep(ctx context.Context) {
	s.sweepUnfulfillable(ctx)
	ids, err := s.lister.ListCancelledEventsWithRefundableOrders(ctx, s.cfg.Events)
	if err != nil {
		s.log.Error("sweeper hoan tien: liet ke su kien huy that bai", "err", err)
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		res, err := refundAll(ctx, s.refunder, app.RefundCancelledEventInput{
			EventID:   id,
			TraceID:   "refund-sweeper-" + id,
			BatchSize: s.cfg.BatchSize,
		}, s.cfg.MaxRounds)
		args := []any{"event_id", id, "so_don_hoan", res.refunded, "so_don_loi", res.failed,
			"so_don_ben_khac_giu", res.inProgress, "tong_tien", res.amount, "so_lo", res.rounds}
		switch {
		case err != nil:
			s.log.Warn("sweeper hoan tien: chua xong su kien, vong sau thu tiep", append(args, "err", err)...)
		case !res.done:
			s.log.Warn("sweeper hoan tien: con don chua hoan, vong sau thu tiep", args...)
		case res.refunded > 0:
			s.log.Info("sweeper hoan tien: da hoan don con sot cua su kien huy", args...)
		}
	}
}

// sweepUnfulfillable hoan mot lo don het ve moi vong; don loi duoc thu lai o vong sau.
func (s *RefundSweeper) sweepUnfulfillable(ctx context.Context) {
	if s.unfulfillable == nil {
		return
	}
	out, err := s.unfulfillable.ExecuteUnfulfillable(ctx, s.cfg.BatchSize)
	args := []any{"so_don_hoan", out.RefundedCount, "so_don_loi", out.FailedCount, "tong_tien", out.TotalAmount}
	switch {
	case err != nil:
		s.log.Error("sweeper hoan tien: hoan don het ve that bai", append(args, "err", err)...)
	case out.FailedCount > 0:
		s.log.Warn("sweeper hoan tien: con don het ve chua hoan, vong sau thu tiep", args...)
	case out.RefundedCount > 0:
		s.log.Info("sweeper hoan tien: da hoan don tra tien muon khi het ve", args...)
	}
}
