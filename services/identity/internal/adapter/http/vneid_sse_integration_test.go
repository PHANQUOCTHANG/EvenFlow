//go:build integration

package http_test

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/testx"
	identityHttp "github.com/eventflow/eventflow/services/identity/internal/adapter/http"
	"github.com/redis/go-redis/v9"
)

func sseServer(t *testing.T) (*httptest.Server, *redis.Client) {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: testx.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	h := identityHttp.NewAuthHandler(nil, nil, nil, nil, nil, nil, rdb)
	mux := http.NewServeMux()
	identityHttp.RegisterRoutes(mux, h, sessionTestSecret, nil)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, rdb
}

func TestVNeIDSSE_ThieuSessionIDTra400(t *testing.T) {
	srv, _ := sseServer(t)
	resp, err := http.Get(srv.URL + "/api/v1/auth/vneid/sse")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, muon 400", resp.StatusCode)
	}
}

func TestVNeIDSSE_DayThongBaoRoiDongStream(t *testing.T) {
	srv, rdb := sseServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Header SSE chi gui cung tin dau tien, va pub/sub khong luu tin: phat lai den khi subscriber san sang.
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(100 * time.Millisecond):
				rdb.Publish(context.Background(), "vneid_session:s-123", `{"status":"ok"}`)
			}
		}
	}()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/auth/vneid/sse?session_id=s-123", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}

	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(line) != `data: {"status":"ok"}` {
		t.Fatalf("dong SSE = %q", line)
	}
}

func TestVNeIDSSE_ClientNgatKetNoiThiHandlerThoat(t *testing.T) {
	srv, _ := sseServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/auth/vneid/sse?session_id=s-none", nil)
	done := make(chan error, 1)
	go func() {
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_, err = bufio.NewReader(resp.Body).ReadString('\n')
			_ = resp.Body.Close()
		}
		done <- err
	}()
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("doc phai loi sau khi huy")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("handler khong thoat khi client ngat")
	}
}
