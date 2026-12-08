package otelx

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/eventflow/eventflow/libs/go/httpx"
)

var (
	httpLoadShedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_load_shed_total",
		Help: "Tong so request bi tu choi do qua tai (load shedding), theo muc uu tien va route.",
	}, []string{"service", "priority", "route"})

	httpInFlightRequests = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "http_in_flight_requests",
		Help: "So request HTTP ngan han dang xu ly hien tai.",
	}, []string{"service", "priority"})

	httpCircuitBreakerState = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "http_circuit_breaker_state",
		Help: "Trang thai circuit breaker toi upstream (0=closed, 1=open, 2=half_open).",
	}, []string{"service", "upstream"})

	httpCircuitBreakerTripsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_circuit_breaker_trips_total",
		Help: "So lan circuit breaker chuyen sang trang thai open.",
	}, []string{"service", "upstream"})

	httpCircuitBreakerRejectedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_circuit_breaker_rejected_total",
		Help: "So request bi ngat nhanh do circuit breaker dang open.",
	}, []string{"service", "upstream"})
)

// RecordLoadShed tang bo dem request bi shed khi qua tai.
func RecordLoadShed(service, priority, route string) {
	httpLoadShedTotal.WithLabelValues(service, priority, route).Inc()
}

// SetInFlight cap nhat gauge so request dang xu ly.
func SetInFlight(service, priority string, n int) {
	httpInFlightRequests.WithLabelValues(service, priority).Set(float64(n))
}

// RecordCircuitState cap nhat gauge trang thai circuit breaker (0=closed, 1=open, 2=half_open).
func RecordCircuitState(service, upstream string, state httpx.CircuitState) {
	httpCircuitBreakerState.WithLabelValues(service, upstream).Set(float64(state))
}

// RecordCircuitTrip tang bo dem moi khi circuit breaker ngat sang open.
func RecordCircuitTrip(service, upstream string) {
	httpCircuitBreakerTripsTotal.WithLabelValues(service, upstream).Inc()
}

// RecordCircuitRejected tang bo dem request bi tu choi do mach dang open.
func RecordCircuitRejected(service, upstream string) {
	httpCircuitBreakerRejectedTotal.WithLabelValues(service, upstream).Inc()
}
