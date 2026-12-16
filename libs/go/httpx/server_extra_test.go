package httpx_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/httpx"
)

// Test cho vong doi server (Run/Serve) va StatusWriter: Flush/Unwrap phai giu
// duoc cho SSE cua phong cho.

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestRun_PhucVuRoiTatEmKhiCtxHuy(t *testing.T) {
	addr := freeAddr(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pong") })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- httpx.Run(ctx, httpx.NewServer(addr, mux), 2*time.Second) }()

	var body string
	for i := 0; i < 100; i++ {
		resp, err := http.Get("http://" + addr + "/ping")
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			body = string(b)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if body != "pong" {
		t.Fatalf("server khong phuc vu, body = %q", body)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("tat em thanh cong phai tra nil, nhan %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run khong dung sau khi ctx bi huy")
	}
}

func TestServe_HetGioChoTatEm_TraLoiVaDongCuongBuc(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hang", func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- httpx.Serve(ctx, httpx.NewServer("", mux), ln, 50*time.Millisecond) }()

	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/hang")
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
	<-started
	cancel()

	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "tat em") {
			t.Errorf("het grace phai tra loi tat em, nhan %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve treo qua grace")
	}
	close(release)
}

// plainWriter khong ho tro http.Flusher.
type plainWriter struct {
	h    http.Header
	code int
}

func (p *plainWriter) Header() http.Header         { return p.h }
func (p *plainWriter) Write(b []byte) (int, error) { return len(b), nil }
func (p *plainWriter) WriteHeader(c int)           { p.code = c }

func TestStatusWriter_FlushKhongPanicKhiWriterGocKhongHoTro(t *testing.T) {
	pw := &plainWriter{h: http.Header{}}
	sw := httpx.Track(pw)
	sw.Flush() // khong duoc panic
	if sw.Status() != http.StatusOK {
		t.Errorf("status mac dinh = %d", sw.Status())
	}
}

func TestStatusWriter_FlushChuyenTiepVaDanhDauDaGhi(t *testing.T) {
	rec := httptest.NewRecorder()
	sw := httpx.Track(rec)
	sw.Flush()
	if !rec.Flushed {
		t.Error("Flush phai chuyen tiep cho writer goc")
	}
	sw.WriteHeader(http.StatusTeapot) // header da di, ma khong duoc doi
	if sw.Status() != http.StatusOK {
		t.Errorf("sau Flush ma trang thai la 200, nhan %d", sw.Status())
	}
}

func TestStatusWriter_UnwrapChoResponseController(t *testing.T) {
	rec := httptest.NewRecorder()
	sw := httpx.Track(rec)
	if sw.Unwrap() != http.ResponseWriter(rec) {
		t.Error("Unwrap phai tra writer goc")
	}
	if err := http.NewResponseController(sw).Flush(); err != nil {
		t.Errorf("ResponseController phai flush duoc qua wrapper: %v", err)
	}
	if !rec.Flushed {
		t.Error("writer goc phai duoc flush")
	}
	if httpx.Track(sw) != sw {
		t.Error("Track phai tai su dung StatusWriter co san")
	}
}
