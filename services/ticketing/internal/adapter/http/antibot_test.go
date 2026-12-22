package httpadapter

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eventflow/eventflow/libs/go/idem"
)

type stubBotGuard struct {
	allow     bool
	challenge bool
	err       error

	gotEvent    string
	gotIdentity string
	gotSignals  map[string]any
	calls       int
}

func (s *stubBotGuard) Check(_ context.Context, eventID, identityID string, signals map[string]any) (bool, bool, error) {
	s.calls++
	s.gotEvent = eventID
	s.gotIdentity = identityID
	s.gotSignals = signals
	return s.allow, s.challenge, s.err
}

func newServerWithBots(holds HoldCreator, bots BotGuard) http.Handler {
	h := New(holds, newServerLog()).WithQueueTokens(testQueueSecret).WithBotGuard(bots)
	mux := http.NewServeMux()
	h.Routes(mux, idem.Middleware(&memIdem{},
		idem.WithIdentity(func(r *http.Request) string { return r.Header.Get("X-Identity-Id") })))
	return mux
}

func postWithHeaders(h http.Handler, key, body string, extra map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/v1/events/e1/holds", strings.NewReader(body))
	r.Header.Set(idem.Header, key)
	setPrincipal(r, testUser, testDevice)
	r.Header.Set("X-Queue-Token", validQueueToken(nil))
	for k, v := range extra {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func decodeProblemType(t *testing.T, body []byte) string {
	t.Helper()
	var p struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("decode problem: %v (%s)", err, body)
	}
	return p.Type
}

func TestCreateHold_ForwardsSignalsToBotGuardAndAllows(t *testing.T) {
	holds := &fakeHolds{}
	bots := &stubBotGuard{allow: true}
	srv := newServerWithBots(holds, bots)

	body := `{"ticket_type_id":"tt1","quantity":2,"turnstile_token":"ts-1","signals":{"mouse_moves":5,"render_to_click_ms":320,"seat_sequence_hash":"abcd1234abcd1234"}}`
	w := postWithHeaders(srv, "sig-allow-1", body, map[string]string{
		"X-Forwarded-For": "203.0.113.9",
		"User-Agent":      "Mozilla/5.0 Test",
	})

	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200 body=%s", w.Code, w.Body)
	}
	if holds.calls.Load() != 1 || bots.calls != 1 {
		t.Fatalf("calls holds=%d bots=%d", holds.calls.Load(), bots.calls)
	}
	if bots.gotEvent != "e1" || bots.gotIdentity != testUser {
		t.Fatalf("unexpected target event=%q identity=%q", bots.gotEvent, bots.gotIdentity)
	}
	if bots.gotSignals["_ip"] != "203.0.113.9" || bots.gotSignals["_ua"] != "Mozilla/5.0 Test" ||
		bots.gotSignals["_device_fp"] != testDevice || bots.gotSignals["_turnstile_token"] != "ts-1" {
		t.Fatalf("missing enriched signals: %+v", bots.gotSignals)
	}
	if bots.gotSignals["mouse_moves"] != float64(5) || bots.gotSignals["render_to_click_ms"] != float64(320) ||
		bots.gotSignals["seat_sequence_hash"] != "abcd1234abcd1234" {
		t.Fatalf("missing client signals: %+v", bots.gotSignals)
	}
}

func TestCreateHold_BotGuardUsesTurnstileHeaderFallback(t *testing.T) {
	holds := &fakeHolds{}
	bots := &stubBotGuard{allow: true}
	srv := newServerWithBots(holds, bots)

	w := postWithHeaders(srv, "sig-hdr-1", holdBody, map[string]string{"X-Turnstile-Token": "hdr-ts"})
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", w.Code)
	}
	if bots.gotSignals["_turnstile_token"] != "hdr-ts" {
		t.Fatalf("expected header fallback token, got %v", bots.gotSignals["_turnstile_token"])
	}
}

func TestCreateHold_BotGuardChallengeAndBlockRejectBeforeHold(t *testing.T) {
	cases := []struct {
		name      string
		allow     bool
		challenge bool
		wantType  string
	}{
		{"challenge", false, true, ProblemBotChallenge},
		{"blocked", false, false, ProblemBotBlocked},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			holds := &fakeHolds{}
			bots := &stubBotGuard{allow: c.allow, challenge: c.challenge}
			srv := newServerWithBots(holds, bots)

			w := postWithHeaders(srv, "sig-"+c.name, holdBody, nil)
			if w.Code != http.StatusForbidden {
				t.Fatalf("status=%d want 403 body=%s", w.Code, w.Body)
			}
			if got := decodeProblemType(t, w.Body.Bytes()); got != c.wantType {
				t.Fatalf("problem type=%q want %q", got, c.wantType)
			}
			if holds.calls.Load() != 0 {
				t.Fatalf("holds.Execute must not run on bot rejection, got %d", holds.calls.Load())
			}
		})
	}
}

func TestCreateHold_BotGuardErrorFailsOpen(t *testing.T) {
	holds := &fakeHolds{}
	bots := &stubBotGuard{allow: false, challenge: false, err: errors.New("antibot timeout")}
	srv := newServerWithBots(holds, bots)

	w := postWithHeaders(srv, "sig-err-1", holdBody, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d want 200 (fail-open), body=%s", w.Code, w.Body)
	}
	if holds.calls.Load() != 1 {
		t.Fatalf("holds.Execute must run on fail-open, got %d", holds.calls.Load())
	}
}
