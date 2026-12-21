package proxy_test

import (
	"io"
	"net/http"
	"testing"
)

func TestWaitlistRoute_AuthAndUpstream(t *testing.T) {
	f := newFixture(t)
	path := "/v1/events/" + evUUID + "/queue/waitlist"

	t.Run("khong token tra 401 va khong chuyen tiep", func(t *testing.T) {
		before := f.up.count()
		resp := f.do(t, http.MethodPost, path, "", nil, `{}`)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status %d, muon 401", resp.StatusCode)
		}
		if f.up.count() != before {
			t.Fatal("request khong token da di toi upstream")
		}
	})

	t.Run("buyer da dang nhap duoc chuyen toi waitingroom", func(t *testing.T) {
		resp := f.do(t, http.MethodPost, path, token(t, buyerID, "buyer", f.now), nil, `{}`)
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status %d, muon 200", resp.StatusCode)
		}
		if string(body) != "waitingroom" {
			t.Fatalf("upstream = %q, muon waitingroom", body)
		}
		got := f.up.last(t)
		if got.Method != http.MethodPost || got.Path != path {
			t.Fatalf("upstream saw %s %s", got.Method, got.Path)
		}
	})
}
