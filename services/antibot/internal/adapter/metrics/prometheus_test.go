package metricsadapter

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

func TestProm_ObserveEvaluationCountsActionsRulesAndLatency(t *testing.T) {
	reg := prometheus.NewRegistry()
	p := New(reg)

	p.ObserveEvaluation(domain.ActionBlock, domain.ModeEnforce, []string{"R1", "R2"}, 3*time.Millisecond)
	p.ObserveEvaluation(domain.ActionBlock, domain.ModeEnforce, []string{"R2"}, time.Millisecond)
	p.ObserveEvaluation(domain.ActionAllow, domain.ModeShadow, nil, time.Millisecond)

	if got := testutil.ToFloat64(p.evals.WithLabelValues("BLOCK", "enforce")); got != 2 {
		t.Errorf("BLOCK/enforce=%v want 2", got)
	}
	if got := testutil.ToFloat64(p.evals.WithLabelValues("ALLOW", "shadow")); got != 1 {
		t.Errorf("ALLOW/shadow=%v want 1", got)
	}
	if got := testutil.ToFloat64(p.ruleHits.WithLabelValues("R1")); got != 1 {
		t.Errorf("R1=%v want 1", got)
	}
	if got := testutil.ToFloat64(p.ruleHits.WithLabelValues("R2")); got != 2 {
		t.Errorf("R2=%v want 2", got)
	}
	n, err := testutil.GatherAndCount(reg, "antibot_evaluation_duration_seconds")
	if err != nil || n != 1 {
		t.Fatalf("histogram series=%d err=%v", n, err)
	}
}

func TestNew_RegistersThreeCollectors(t *testing.T) {
	reg := prometheus.NewRegistry()
	p := New(reg)
	p.ObserveEvaluation(domain.ActionAllow, domain.ModeEnforce, []string{"R1"}, time.Millisecond)
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, mf := range mfs {
		names[mf.GetName()] = true
	}
	for _, want := range []string{"antibot_evaluations_total", "antibot_rule_hits_total", "antibot_evaluation_duration_seconds"} {
		if !names[want] {
			t.Errorf("metric %s not registered", want)
		}
	}
}
