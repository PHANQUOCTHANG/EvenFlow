package otelx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/libs/go/otelx"
)

func TestResilienceMetrics_ExportedOnMetricsHandler(t *testing.T) {
	otelx.RecordLoadShed("gateway-test", "low", "GET /api/v1/events/public")
	otelx.SetInFlight("gateway-test", "high", 12)
	otelx.RecordCircuitState("gateway-test", "assistant", httpx.StateOpen)
	otelx.RecordCircuitTrip("gateway-test", "assistant")
	otelx.RecordCircuitRejected("gateway-test", "assistant")

	rec := httptest.NewRecorder()
	otelx.MetricsHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`http_load_shed_total{priority="low",route="GET /api/v1/events/public",service="gateway-test"}`,
		`http_in_flight_requests{priority="high",service="gateway-test"} 12`,
		`http_circuit_breaker_state{service="gateway-test",upstream="assistant"} 1`,
		`http_circuit_breaker_trips_total{service="gateway-test",upstream="assistant"}`,
		`http_circuit_breaker_rejected_total{service="gateway-test",upstream="assistant"}`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q", want)
		}
	}
}
