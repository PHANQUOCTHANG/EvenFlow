package otelx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func TestLogHandler_WithGroupVaWithAttrsVanGanTraceID(t *testing.T) {
	rec := newRecorder(t)
	_ = rec
	var buf bytes.Buffer
	log := slog.New(LogHandler(slog.NewJSONHandler(&buf, nil))).With("svc", "x").WithGroup("g")

	ctx, span := otel.Tracer("t").Start(context.Background(), "op")
	defer span.End()
	log.InfoContext(ctx, "hello", "k", "v")

	var out map[string]any
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["svc"] != "x" {
		t.Errorf("thieu attr tu With: %v", out)
	}
	g, ok := out["g"].(map[string]any)
	if !ok || g["k"] != "v" {
		t.Fatalf("thuoc tinh phai nam trong nhom g: %v", out)
	}
	if g["trace_id"] != span.SpanContext().TraceID().String() {
		t.Errorf("trace_id sai/thieu: %v", g)
	}
}

func TestStartSpan_GhiSpanConVaLoi(t *testing.T) {
	rec := newRecorder(t)

	ctx, end := StartSpan(context.Background(), "redis.hold", attribute.String("k", "v"))
	if !trace.SpanContextFromContext(ctx).IsValid() {
		t.Fatal("ctx tra ve phai mang span")
	}
	end(nil)

	_, end = StartSpan(context.Background(), "redis.fail")
	end(errors.New("boom"))

	spans := rec.Ended()
	if len(spans) != 2 {
		t.Fatalf("mong 2 span, duoc %d", len(spans))
	}
	if spans[0].Name() != "redis.hold" || spans[0].Status().Code != codes.Unset {
		t.Errorf("span thanh cong sai: %s %v", spans[0].Name(), spans[0].Status())
	}
	if len(spans[0].Attributes()) != 1 {
		t.Errorf("thieu attribute: %v", spans[0].Attributes())
	}
	if spans[1].Status().Code != codes.Error || spans[1].Status().Description != "boom" {
		t.Errorf("span loi phai danh dau Error/boom: %v", spans[1].Status())
	}
	if len(spans[1].Events()) != 1 {
		t.Errorf("phai ghi loi thanh event: %v", spans[1].Events())
	}
}

func TestInit_CoEndpoint_TaoExporterVaShutdownDuoc(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})

	shutdown, err := Init(context.Background(), "svc-otlp")
	if err != nil {
		t.Fatalf("Init co endpoint: %v", err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Errorf("shutdown khi chua co span: %v", err)
	}
}

func TestServeMetrics_PhucVuMetricRoiDungKhiCtxHuy(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- ServeMetrics(ctx, addr, slog.New(slog.NewJSONHandler(io.Discard, nil))) }()

	var status int
	var body string
	for i := 0; i < 100; i++ {
		resp, err := http.Get("http://" + addr + "/metrics")
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			status, body = resp.StatusCode, string(b)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status != http.StatusOK || !strings.Contains(body, "go_goroutines") {
		t.Errorf("GET /metrics = %d, body thieu metric Go runtime", status)
	}
	resp, err := http.Post("http://"+addr+"/metrics", "text/plain", nil)
	if err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			t.Error("chi GET /metrics duoc phuc vu")
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("ServeMetrics tat em phai tra nil: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ServeMetrics khong dung")
	}
}
