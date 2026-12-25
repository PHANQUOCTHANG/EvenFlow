package worker_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/eventflow/eventflow/services/event/internal/worker"
)

type scriptedOpener struct {
	ids []uuid.UUID
	err error
}

func (s scriptedOpener) OpenDueSales(context.Context, time.Time) ([]uuid.UUID, error) {
	return s.ids, s.err
}

func TestSaleOpener_OpenDue_LogMoiSuKienDaMoVaLoiDB(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	a, b := uuid.New(), uuid.New()

	worker.NewSaleOpener(scriptedOpener{ids: []uuid.UUID{a, b}}, 0, log).OpenDue(context.Background())
	out := buf.String()
	if !strings.Contains(out, a.String()) || !strings.Contains(out, b.String()) || !strings.Contains(out, "ON_SALE") {
		t.Fatalf("phai log tung su kien da mo: %s", out)
	}

	buf.Reset()
	worker.NewSaleOpener(scriptedOpener{err: errors.New("db sap")}, time.Second, log).OpenDue(context.Background())
	if !strings.Contains(buf.String(), "db sap") || !strings.Contains(buf.String(), "level=ERROR") {
		t.Fatalf("loi DB phai duoc log o muc ERROR: %q", buf.String())
	}

	// Dang tat (ctx da huy): loi do huy khong phai su co, khong log.
	buf.Reset()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	worker.NewSaleOpener(scriptedOpener{err: context.Canceled}, time.Second, log).OpenDue(ctx)
	if buf.Len() != 0 {
		t.Fatalf("loi khi dang tat khong duoc log: %q", buf.String())
	}
}
