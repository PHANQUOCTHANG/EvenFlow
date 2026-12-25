package httpadapter

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/antibot/internal/app"
	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

type stubFeatures struct {
	st         domain.BehaviorState
	markErr    error
	markedKeys []string
}

func (s *stubFeatures) RecordAndFetch(context.Context, domain.EvaluationInput) (domain.BehaviorState, error) {
	return s.st, nil
}
func (s *stubFeatures) MarkUnblocked(_ context.Context, e, i string, _ time.Duration) error {
	s.markedKeys = append(s.markedKeys, e+"/"+i)
	return s.markErr
}

type stubRepo struct {
	mu      sync.Mutex
	saved   []domain.Decision
	list    []domain.Decision
	listErr error
	gotArgs string
	gotLim  int
}

func (r *stubRepo) Save(_ context.Context, d domain.Decision) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saved = append(r.saved, d)
	return nil
}
func (r *stubRepo) ListByEvent(_ context.Context, e string, limit int) ([]domain.Decision, error) {
	r.gotArgs, r.gotLim = e, limit
	return r.list, r.listErr
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func newMux(t *testing.T, mode domain.Mode, feat *stubFeatures, repo *stubRepo, withManage bool) *http.ServeMux {
	t.Helper()
	eval := app.NewEvaluateJoin(feat, nil, nil, mode, domain.DefaultThresholds(), quietLog())
	var manage *app.ManageDecisions
	if withManage {
		manage = app.NewManageDecisions(repo, feat)
	}
	mux := http.NewServeMux()
	NewHandler(eval, manage, quietLog()).Routes(mux)
	return mux
}

func do(mux http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func TestEvaluate_CleanRequestIsAllowed(t *testing.T) {
	mux := newMux(t, domain.ModeEnforce, &stubFeatures{}, &stubRepo{}, true)
	rr := do(mux, "POST", "/internal/v1/antibot/evaluate", `{"event_id":"e","identity_id":"i","ip":"1.2.3.4","user_agent":"Mozilla/5.0"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body)
	}
	var res app.EvaluationResult
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !res.Allow || res.Action != domain.ActionAllow || res.Score != 0 || len(res.FiredRules) != 0 {
		t.Fatalf("unexpected result %+v", res)
	}
}

func TestEvaluate_SignalsAreParsedAndScored(t *testing.T) {
	mux := newMux(t, domain.ModeEnforce, &stubFeatures{}, &stubRepo{}, true)
	rr := do(mux, "POST", "/internal/v1/antibot/evaluate",
		`{"event_id":"e","identity_id":"i","user_agent":"Mozilla/5.0","signals":{"render_to_click_ms":50}}`)
	var res app.EvaluationResult
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if rr.Code != 200 || !res.Challenge || res.Allow || res.Action != domain.ActionChallenge ||
		len(res.FiredRules) != 1 || res.FiredRules[0] != "R2" || res.Score != 0.35 {
		t.Fatalf("status=%d res=%+v", rr.Code, res)
	}
}

func TestEvaluate_BlockedBotGetsBlockAction(t *testing.T) {
	feat := &stubFeatures{st: domain.BehaviorState{DeviceIdentityCount: 9, CardIdentityCount: 9}}
	mux := newMux(t, domain.ModeEnforce, feat, &stubRepo{}, true)
	rr := do(mux, "POST", "/internal/v1/antibot/evaluate",
		`{"event_id":"e","identity_id":"i","user_agent":"curl/8","signals":{"render_to_click_ms":10}}`)
	var res app.EvaluationResult
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	if rr.Code != 200 || res.Allow || res.Action != domain.ActionBlock {
		t.Fatalf("status=%d res=%+v", rr.Code, res)
	}
}

func TestEvaluate_BadRequests(t *testing.T) {
	mux := newMux(t, domain.ModeEnforce, &stubFeatures{}, &stubRepo{}, true)
	for name, body := range map[string]string{
		"malformed json":   `{not json`,
		"missing event":    `{"identity_id":"i"}`,
		"missing identity": `{"event_id":"e"}`,
		"empty object":     `{}`,
	} {
		rr := do(mux, "POST", "/internal/v1/antibot/evaluate", body)
		if rr.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d want 400 (body %s)", name, rr.Code, rr.Body)
		}
	}
}

func TestEvaluate_RejectsWrongMethod(t *testing.T) {
	mux := newMux(t, domain.ModeEnforce, &stubFeatures{}, &stubRepo{}, true)
	if rr := do(mux, "GET", "/internal/v1/antibot/evaluate", ""); rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d want 405", rr.Code)
	}
}

func TestListDecisions_BothRoutesReturnDecisions(t *testing.T) {
	for _, path := range []string{"/v1/ops/antibot/decisions", "/v1/moderator/antibot/decisions"} {
		repo := &stubRepo{list: []domain.Decision{{EventID: "e1", IdentityID: "i1", Action: domain.ActionBlock, FiredRules: []string{"R2"}}}}
		mux := newMux(t, domain.ModeEnforce, &stubFeatures{}, repo, true)
		rr := do(mux, "GET", path+"?event_id=e1&limit=20", "")
		var out struct {
			Decisions []domain.Decision `json:"decisions"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || rr.Code != 200 {
			t.Fatalf("%s: status %d err %v", path, rr.Code, err)
		}
		if len(out.Decisions) != 1 || out.Decisions[0].Action != domain.ActionBlock || out.Decisions[0].FiredRules[0] != "R2" {
			t.Fatalf("%s: %+v", path, out)
		}
		if repo.gotArgs != "e1" || repo.gotLim != 20 {
			t.Fatalf("%s: repo got event=%q limit=%d", path, repo.gotArgs, repo.gotLim)
		}
	}
}

func TestListDecisions_EmptyIsJSONArrayAndBadLimitDefaults(t *testing.T) {
	repo := &stubRepo{}
	mux := newMux(t, domain.ModeEnforce, &stubFeatures{}, repo, true)
	rr := do(mux, "GET", "/v1/ops/antibot/decisions?event_id=e&limit=abc", "")
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"decisions":[]`) {
		t.Fatalf("status %d body %s (must be [] not null)", rr.Code, rr.Body)
	}
	if repo.gotLim != 50 {
		t.Fatalf("unparseable limit must fall back to 50, got %d", repo.gotLim)
	}
}

func TestListDecisions_RepoErrorIs500(t *testing.T) {
	mux := newMux(t, domain.ModeEnforce, &stubFeatures{}, &stubRepo{listErr: errors.New("pg")}, true)
	if rr := do(mux, "GET", "/v1/ops/antibot/decisions?event_id=e", ""); rr.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rr.Code)
	}
}

func TestManageEndpoints_Unavailable503WithoutStore(t *testing.T) {
	mux := newMux(t, domain.ModeEnforce, &stubFeatures{}, &stubRepo{}, false)
	if rr := do(mux, "GET", "/v1/ops/antibot/decisions", ""); rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("list status %d", rr.Code)
	}
	if rr := do(mux, "POST", "/v1/ops/antibot/unblock", `{"event_id":"e","identity_id":"i"}`); rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("unblock status %d", rr.Code)
	}
}

func TestUnblock_SuccessMarksFeatureStoreAndWritesAudit(t *testing.T) {
	for _, path := range []string{"/v1/ops/antibot/unblock", "/v1/moderator/antibot/unblock"} {
		feat, repo := &stubFeatures{}, &stubRepo{}
		mux := newMux(t, domain.ModeEnforce, feat, repo, true)
		rr := do(mux, "POST", path, `{"event_id":"e","identity_id":"i"}`)
		if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"unblocked"`) {
			t.Fatalf("%s: status %d body %s", path, rr.Code, rr.Body)
		}
		if len(feat.markedKeys) != 1 || feat.markedKeys[0] != "e/i" {
			t.Fatalf("%s: marked %v", path, feat.markedKeys)
		}
		if len(repo.saved) != 1 || repo.saved[0].FiredRules[0] != "MANUAL_UNBLOCK" {
			t.Fatalf("%s: audit %+v", path, repo.saved)
		}
	}
}

func TestUnblock_ValidationAndFailureStatuses(t *testing.T) {
	mux := newMux(t, domain.ModeEnforce, &stubFeatures{}, &stubRepo{}, true)
	if rr := do(mux, "POST", "/v1/ops/antibot/unblock", `{oops`); rr.Code != 400 {
		t.Fatalf("bad json status %d", rr.Code)
	}
	if rr := do(mux, "POST", "/v1/ops/antibot/unblock", `{"event_id":"e"}`); rr.Code != 400 {
		t.Fatalf("missing identity status %d", rr.Code)
	}
	failing := newMux(t, domain.ModeEnforce, &stubFeatures{markErr: errors.New("redis")}, &stubRepo{}, true)
	if rr := do(failing, "POST", "/v1/ops/antibot/unblock", `{"event_id":"e","identity_id":"i"}`); rr.Code != 500 {
		t.Fatalf("store failure status %d", rr.Code)
	}
}
