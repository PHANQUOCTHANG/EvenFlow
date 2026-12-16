package idem

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Nhanh loi cua middleware: body doc hong, store tra trang thai la, Abandon/Complete
// that bai, client ngat giua chung. Moi truong hop phai tra loi chuan va ghi log, khong
// de lo chi tiet noi bo cho client.

type scriptedStore struct {
	begin       func() (Outcome, error)
	completeErr error
	abandonErr  error
	abandoned   int
	completed   int
}

func (s *scriptedStore) Begin(context.Context, Request, time.Duration, time.Duration) (Outcome, error) {
	return s.begin()
}
func (s *scriptedStore) Complete(context.Context, Request, string, Response) error {
	s.completed++
	return s.completeErr
}
func (s *scriptedStore) Abandon(context.Context, Request, string) error {
	s.abandoned++
	return s.abandonErr
}

func acquiredStore() *scriptedStore {
	return &scriptedStore{begin: func() (Outcome, error) { return Outcome{State: Acquired, Token: "t"}, nil }}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

func logBuf() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

func post(h http.Handler, body *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, body)
	return w
}

func newReq(key string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/holds", strings.NewReader(`{"a":1}`))
	r.Header.Set(Header, key)
	return r
}

func TestMiddleware_BodyKhongDocDuoc_400KhongChamStore(t *testing.T) {
	st := acquiredStore()
	st.begin = func() (Outcome, error) { t.Fatal("khong duoc cham store khi body hong"); return Outcome{}, nil }
	h := Middleware(st)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("handler khong duoc chay") }))

	r := httptest.NewRequest(http.MethodPost, "/v1/holds", errReader{})
	r.Header.Set(Header, "k1")
	w := post(h, r)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, mong 400", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestMiddleware_TrangThaiLa_503VaGhiLog(t *testing.T) {
	log, buf := logBuf()
	st := &scriptedStore{begin: func() (Outcome, error) { return Outcome{State: State(99)}, nil }}
	h := Middleware(st, WithLogger(log))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("khong biet trang thai thi khong duoc chay handler")
	}))

	w := post(h, newReq("k1"))
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, mong 503", w.Code)
	}
	if !strings.Contains(buf.String(), "level=ERROR") || !strings.Contains(buf.String(), "state=99") {
		t.Errorf("phai ghi log loi kem state: %s", buf.String())
	}
	if strings.Contains(w.Body.String(), "99") {
		t.Errorf("khong lo state noi bo cho client: %s", w.Body.String())
	}
}

func TestMiddleware_BeginLoi_503KhongLoChiTiet(t *testing.T) {
	log, buf := logBuf()
	st := &scriptedStore{begin: func() (Outcome, error) { return Outcome{}, errors.New("pq: password=secret") }}
	h := Middleware(st, WithLogger(log))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("khong giu duoc khoa thi khong chay handler")
	}))
	w := post(h, newReq("k1"))
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "secret") {
		t.Errorf("response lo loi noi bo: %s", w.Body.String())
	}
	if !strings.Contains(buf.String(), "idempotency") {
		t.Errorf("thieu log: %s", buf.String())
	}
}

func TestMiddleware_Handler5xx_AbandonLoi_VanTraResponseVaGhiLog(t *testing.T) {
	log, buf := logBuf()
	st := acquiredStore()
	st.abandonErr = errors.New("db down")
	h := Middleware(st, WithLogger(log))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	w := post(h, newReq("k1"))
	if w.Code != http.StatusBadGateway {
		t.Errorf("status = %d, mong 502 cua handler", w.Code)
	}
	if st.abandoned != 1 || st.completed != 0 {
		t.Errorf("5xx phai Abandon chu khong Complete: abandoned=%d completed=%d", st.abandoned, st.completed)
	}
	if !strings.Contains(buf.String(), "khong xoa duoc khoa") {
		t.Errorf("phai log khi Abandon loi: %s", buf.String())
	}
}

func TestMiddleware_CompleteLoi_VanTraResponseThat(t *testing.T) {
	log, buf := logBuf()
	st := acquiredStore()
	st.completeErr = ErrLeaseLost
	h := Middleware(st, WithLogger(log))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":1}`))
	}))
	w := post(h, newReq("k1"))
	if w.Code != http.StatusCreated || w.Body.String() != `{"id":1}` {
		t.Errorf("client van phai nhan response that: %d %q", w.Code, w.Body.String())
	}
	if !strings.Contains(buf.String(), "khong luu duoc response") {
		t.Errorf("thieu log: %s", buf.String())
	}
}

func TestMiddleware_HandlerPanic_AbandonLoiVanNemPanicTiep(t *testing.T) {
	log, buf := logBuf()
	st := acquiredStore()
	st.abandonErr = errors.New("db down")
	h := Middleware(st, WithLogger(log))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))

	defer func() {
		if r := recover(); r != "boom" {
			t.Errorf("panic phai di tiep cho Recover, nhan %v", r)
		}
		if st.abandoned != 1 {
			t.Errorf("panic phai Abandon khoa, abandoned = %d", st.abandoned)
		}
		if !strings.Contains(buf.String(), "sau panic") {
			t.Errorf("thieu log: %s", buf.String())
		}
	}()
	post(h, newReq("k1"))
}

type failingWriter struct{ *httptest.ResponseRecorder }

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestMiddleware_ClientNgatKhiGhi_KhongPanicVaDaLuuKetQua(t *testing.T) {
	log, _ := logBuf()
	st := acquiredStore()
	h := Middleware(st, WithLogger(log))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	h.ServeHTTP(failingWriter{httptest.NewRecorder()}, newReq("k1"))
	if st.completed != 1 {
		t.Errorf("ket qua phai duoc luu truoc khi ghi cho client: completed = %d", st.completed)
	}
}
