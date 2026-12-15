package metricsadapter

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

type Prom struct {
	evals    *prometheus.CounterVec
	ruleHits *prometheus.CounterVec
	duration prometheus.Histogram
}

func New(reg prometheus.Registerer) *Prom {
	evals := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "antibot_evaluations_total",
		Help: "Tong so luot cham diem anti-bot theo hanh dong va che do.",
	}, []string{"action", "mode"})

	ruleHits := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "antibot_rule_hits_total",
		Help: "So lan kich hoat tung luat R1-R7.",
	}, []string{"rule"})

	duration := prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "antibot_evaluation_duration_seconds",
		Help:    "Do tre cham diem anti-bot in-path.",
		Buckets: []float64{0.0005, 0.001, 0.002, 0.005, 0.01, 0.025, 0.05},
	})

	reg.MustRegister(evals, ruleHits, duration)
	return &Prom{evals: evals, ruleHits: ruleHits, duration: duration}
}

func (p *Prom) ObserveEvaluation(action domain.Action, mode domain.Mode, rules []string, d time.Duration) {
	p.evals.WithLabelValues(string(action), string(mode)).Inc()
	for _, r := range rules {
		p.ruleHits.WithLabelValues(r).Inc()
	}
	p.duration.Observe(d.Seconds())
}
