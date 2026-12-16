package metricsadapter_test

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	metricsadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/metrics"
	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

func TestObserveEvaluation_DemTheoHanhDongCheDoVaLuat(t *testing.T) {
	reg := prometheus.NewRegistry()
	p := metricsadapter.New(reg)

	p.ObserveEvaluation(domain.ActionBlock, domain.ModeEnforce, []string{"R4", "R6"}, 2*time.Millisecond)
	p.ObserveEvaluation(domain.ActionBlock, domain.ModeEnforce, []string{"R4"}, 3*time.Millisecond)
	p.ObserveEvaluation(domain.ActionSlowLane, domain.ModeShadow, nil, 400*time.Microsecond)

	want := `
# HELP antibot_evaluations_total Tong so luot cham diem anti-bot theo hanh dong va che do.
# TYPE antibot_evaluations_total counter
antibot_evaluations_total{action="BLOCK",mode="enforce"} 2
antibot_evaluations_total{action="SLOW_LANE",mode="shadow"} 1
# HELP antibot_rule_hits_total So lan kich hoat tung luat R1-R7.
# TYPE antibot_rule_hits_total counter
antibot_rule_hits_total{rule="R4"} 2
antibot_rule_hits_total{rule="R6"} 1
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want),
		"antibot_evaluations_total", "antibot_rule_hits_total"); err != nil {
		t.Fatal(err)
	}
}

// Histogram do tre: dem du so lan va dung bucket <= 5ms (muc tieu p99 cua EVF-101).
func TestObserveEvaluation_HistogramDoTre(t *testing.T) {
	reg := prometheus.NewRegistry()
	p := metricsadapter.New(reg)
	p.ObserveEvaluation(domain.ActionAllow, domain.ModeEnforce, nil, 400*time.Microsecond)
	p.ObserveEvaluation(domain.ActionAllow, domain.ModeEnforce, nil, 4*time.Millisecond)
	p.ObserveEvaluation(domain.ActionAllow, domain.ModeEnforce, nil, 30*time.Millisecond)

	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		if mf.GetName() != "antibot_evaluation_duration_seconds" {
			continue
		}
		h := mf.GetMetric()[0].GetHistogram()
		if h.GetSampleCount() != 3 {
			t.Fatalf("sample_count = %d, muon 3", h.GetSampleCount())
		}
		for _, b := range h.GetBucket() {
			if b.GetUpperBound() == 0.005 && b.GetCumulativeCount() != 2 {
				t.Fatalf("bucket le=0.005 = %d, muon 2", b.GetCumulativeCount())
			}
		}
		return
	}
	t.Fatal("khong thay antibot_evaluation_duration_seconds")
}

// Dang ky hai lan tren cung registry la loi cau hinh luc khoi dong: phai panic ngay.
func TestNew_DangKyTrungThiPanic(t *testing.T) {
	reg := prometheus.NewRegistry()
	metricsadapter.New(reg)
	defer func() {
		if recover() == nil {
			t.Fatal("dang ky trung metric ma khong panic")
		}
	}()
	metricsadapter.New(reg)
}
