package httpadapter_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	httpadapter "github.com/eventflow/eventflow/services/antibot/internal/adapter/http"
	"github.com/eventflow/eventflow/services/antibot/internal/app"
	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

// --- fake port ------------------------------------------------------------------------------

type fakeFeatures struct {
	mu          sync.Mutex
	st          domain.BehaviorState
	gotInput    domain.EvaluationInput
	unblockErr  error
	unblockedEv string
	unblockedID string
	unblockTTL  time.Duration
}

func (f *fakeFeatures) RecordAndFetch(_ context.Context, in domain.EvaluationInput) (domain.BehaviorState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotInput = in
	return f.st, nil
}

func (f *fakeFeatures) MarkUnblocked(_ context.Context, eventID, identityID string, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unblockErr != nil {
		return f.unblockErr
	}
	f.unblockedEv, f.unblockedID, f.unblockTTL = eventID, identityID, ttl
	return nil
}

type fakeRepo struct {
	mu        sync.Mutex
	saved     []domain.Decision
	list      []domain.Decision
	listErr   error
	gotEvent  string
	gotLimit  int
	listCalls int
}

func (r *fakeRepo) Save(_ context.Context, d domain.Decision) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saved = append(r.saved, d)
	return nil
}

func (r *fakeRepo) ListByEvent(_ context.Context, eventID string, limit int) ([]domain.Decision, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.listCalls++
	r.gotEvent, r.gotLimit = eventID, limit
	return r.list, r.listErr
}

// --- helper -------------------------------------------------------------------------------------

var quietLog = slog.New(slog.NewTextHandler(io.Discard, nil))

type harness struct {
	mux      *http.ServeMux
	features *fakeFeatures
	repo     *fakeRepo
}

// newHarness dung handler voi use case THAT cua tang app; chi port la gia.
// repo == nil o EvaluateJoin de khong phai doi goroutine luu bat dong bo.
func newHarness(t *testing.T, withManage bool) harness {
	t.Helper()
	h := harness{mux: http.NewServeMux(), features: &fakeFeatures{}, repo: &fakeRepo{}}
	eval := app.NewEvaluateJoin(h.features, nil, nil, domain.ModeEnforce, domain.DefaultThresholds(), quietLog)
	var manage *app.ManageDecisions
	if withManage {
		manage = app.NewManageDecisions(h.repo, h.features)
	}
	httpadapter.NewHandler(eval, manage, quietLog).Routes(h.mux)
	return h
}

func (h harness) do(t *testing.T, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(method, target, rd))
	return rec
}

// assertProblem kiem loi theo RFC 7807: dung ma, dung content-type, body co status khop.
func assertProblem(t *testing.T, rec *httptest.ResponseRecorder, code int) map[string]any {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, muon %d; body=%s", rec.Code, code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q, muon application/problem+json", ct)
	}
	var p map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("body khong phai JSON: %v (%s)", err, rec.Body)
	}
	if p["status"] != float64(code) || p["title"] != http.StatusText(code) || p["detail"] == "" {
		t.Fatalf("problem thieu truong: %+v", p)
	}
	return p
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("giai ma body: %v (%s)", err, rec.Body)
	}
	return v
}

const (
	evID  = "11111111-1111-4111-8111-111111111111"
	idnID = "22222222-2222-4222-8222-222222222222"
)

// --- POST /internal/v1/antibot/evaluate ---------------------------------------------------------

// Request JSON duoc anh xa du vao domain.EvaluationInput, ke ca map signals tho.
func TestEvaluate_AnhXaRequestVaoUseCase(t *testing.T) {
	h := newHarness(t, true)
	body := `{"event_id":"` + evID + `","identity_id":"` + idnID + `","ip":"203.0.113.7",
		"user_agent":"Mozilla/5.0","device_fp":"fp-1","turnstile_token":"tk",
		"signals":{"mouse_moves":12,"render_to_click_ms":800,"card_hash":" card-1 ","seat_sequence_hash":"seq-1"}}`

	rec := h.do(t, http.MethodPost, "/internal/v1/antibot/evaluate", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body)
	}
	in := h.features.gotInput
	if in.EventID != evID || in.IdentityID != idnID || in.IP != "203.0.113.7" ||
		in.UserAgent != "Mozilla/5.0" || in.DeviceFP != "fp-1" || in.TurnstileToken != "tk" {
		t.Fatalf("input sai: %+v", in)
	}
	if !in.Signals.HasInteraction || in.Signals.MouseMoves != 12 || in.Signals.RenderToClickMs != 800 ||
		in.Signals.CardHash != "card-1" || in.Signals.SeatSequenceHash != "seq-1" {
		t.Fatalf("signals sai: %+v", in.Signals)
	}
	if in.NowMs == 0 {
		t.Fatal("NowMs phai duoc use case dien khi client khong gui")
	}
}

// Nguoi dung sach: 200 + allow, khong luat nao kich hoat; fired_rules la mang rong chu khong null.
func TestEvaluate_NguoiDungSachDuocQua(t *testing.T) {
	h := newHarness(t, true)
	rec := h.do(t, http.MethodPost, "/internal/v1/antibot/evaluate",
		`{"event_id":"`+evID+`","identity_id":"`+idnID+`","user_agent":"Mozilla/5.0",
		  "signals":{"mouse_moves":5,"render_to_click_ms":900}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	res := decodeJSON[map[string]any](t, rec)
	if res["allow"] != true || res["action"] != "ALLOW" || res["challenge"] != false || res["slow_lane"] != false {
		t.Fatalf("ket qua = %+v, muon ALLOW", res)
	}
	if rules, ok := res["fired_rules"].([]any); !ok || len(rules) != 0 {
		t.Fatalf("fired_rules = %#v, muon []", res["fired_rules"])
	}
}

// Trang thai cua so cho thay cum thiet bi + the dung chung + lap ghe -> BLOCK, tra ve luat da kich hoat.
func TestEvaluate_BotBiChanVaGiaiThichDuoc(t *testing.T) {
	h := newHarness(t, true)
	h.features.st = domain.BehaviorState{DeviceIdentityCount: 9, CardIdentityCount: 9, SeatRepeatCount: 4}
	rec := h.do(t, http.MethodPost, "/internal/v1/antibot/evaluate",
		`{"event_id":"`+evID+`","identity_id":"`+idnID+`","user_agent":"Mozilla/5.0",
		  "signals":{"mouse_moves":5,"render_to_click_ms":900}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body)
	}
	var res app.EvaluationResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Allow || res.Action != domain.ActionBlock || res.RawAction != domain.ActionBlock || res.Score != 1.0 {
		t.Fatalf("ket qua = %+v, muon BLOCK score 1.0", res)
	}
	for _, r := range []string{"R4", "R6", "R7"} {
		if !slices.Contains(res.FiredRules, r) {
			t.Fatalf("fired_rules = %v, thieu %s", res.FiredRules, r)
		}
	}
}

func TestEvaluate_LoiDauVao(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"json hong", `{"event_id":`},
		{"body rong", ``},
		{"thieu event_id", `{"identity_id":"` + idnID + `"}`},
		{"thieu identity_id", `{"event_id":"` + evID + `"}`},
		{"signals sai kieu", `{"event_id":"` + evID + `","identity_id":"` + idnID + `","signals":[1,2]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, true)
			assertProblem(t, h.do(t, http.MethodPost, "/internal/v1/antibot/evaluate", tc.body), http.StatusBadRequest)
		})
	}
}

func TestEvaluate_SaiMethodBiTuChoi(t *testing.T) {
	h := newHarness(t, true)
	if rec := h.do(t, http.MethodGet, "/internal/v1/antibot/evaluate", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET evaluate: status = %d, muon 405", rec.Code)
	}
}

// --- GET /v1/{ops,moderator}/antibot/decisions -------------------------------------------------

func TestListDecisions_CaHaiDuongDanTraDanhSach(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, path := range []string{"/v1/ops/antibot/decisions", "/v1/moderator/antibot/decisions"} {
		t.Run(path, func(t *testing.T) {
			h := newHarness(t, true)
			h.repo.list = []domain.Decision{{
				ID: 7, EventID: evID, IdentityID: idnID, Score: 0.9,
				Action: domain.ActionBlock, FiredRules: []string{"R4", "R6"}, CreatedAt: created,
			}}
			rec := h.do(t, http.MethodGet, path+"?event_id="+evID+"&limit=10", "")
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body=%s", rec.Code, rec.Body)
			}
			if h.repo.gotEvent != evID || h.repo.gotLimit != 10 {
				t.Fatalf("repo nhan event=%q limit=%d", h.repo.gotEvent, h.repo.gotLimit)
			}
			got := decodeJSON[struct {
				Decisions []domain.Decision `json:"decisions"`
			}](t, rec)
			if len(got.Decisions) != 1 || got.Decisions[0].ID != 7 || got.Decisions[0].Action != domain.ActionBlock ||
				!slices.Equal(got.Decisions[0].FiredRules, []string{"R4", "R6"}) || !got.Decisions[0].CreatedAt.Equal(created) {
				t.Fatalf("decisions = %+v", got.Decisions)
			}
		})
	}
}

// limit khong hop le (thieu, chu, am, qua 200) roi ve mac dinh 50 o tang app; limit hop le giu nguyen.
func TestListDecisions_ChuanHoaLimit(t *testing.T) {
	cases := map[string]int{"": 50, "abc": 50, "-3": 50, "0": 50, "201": 50, "1": 1, "200": 200}
	for raw, want := range cases {
		h := newHarness(t, true)
		rec := h.do(t, http.MethodGet, "/v1/ops/antibot/decisions?limit="+raw, "")
		if rec.Code != http.StatusOK || h.repo.gotLimit != want {
			t.Fatalf("limit=%q: status=%d repo limit=%d, muon %d", raw, rec.Code, h.repo.gotLimit, want)
		}
		if h.repo.gotEvent != "" {
			t.Fatalf("khong truyen event_id ma repo nhan %q", h.repo.gotEvent)
		}
	}
}

// Danh sach rong tra ve [] chu khong phai null de UI khong phai xu ly hai truong hop.
func TestListDecisions_RongLaMangRong(t *testing.T) {
	h := newHarness(t, true)
	rec := h.do(t, http.MethodGet, "/v1/ops/antibot/decisions", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"decisions":[]`) {
		t.Fatalf("status=%d body=%s, muon decisions:[]", rec.Code, rec.Body)
	}
}

// Loi kho luu tru: 500 va KHONG lo chi tiet noi bo ra detail.
func TestListDecisions_LoiRepoTra500KhongLoChiTiet(t *testing.T) {
	h := newHarness(t, true)
	h.repo.listErr = errors.New(`pq: relation "bot_decisions" does not exist`)
	p := assertProblem(t, h.do(t, http.MethodGet, "/v1/ops/antibot/decisions", ""), http.StatusInternalServerError)
	if strings.Contains(p["detail"].(string), "bot_decisions") {
		t.Fatalf("detail lo loi noi bo: %q", p["detail"])
	}
}

// Khong co Postgres (manage == nil): ca doc lan go chan tra 503.
func TestKhongCoKhoLuuTru_Tra503(t *testing.T) {
	h := newHarness(t, false)
	assertProblem(t, h.do(t, http.MethodGet, "/v1/moderator/antibot/decisions", ""), http.StatusServiceUnavailable)
	assertProblem(t, h.do(t, http.MethodPost, "/v1/ops/antibot/unblock",
		`{"event_id":"`+evID+`","identity_id":"`+idnID+`"}`), http.StatusServiceUnavailable)
	if h.features.unblockedID != "" {
		t.Fatal("503 ma van danh dau go chan")
	}
}

// --- POST /v1/{ops,moderator}/antibot/unblock --------------------------------------------------

// Go chan: danh dau 24h tren feature store va ghi mot dong MANUAL_UNBLOCK de truy vet (BR-B1).
func TestUnblock_DanhDauVaGhiVet(t *testing.T) {
	for _, path := range []string{"/v1/ops/antibot/unblock", "/v1/moderator/antibot/unblock"} {
		t.Run(path, func(t *testing.T) {
			h := newHarness(t, true)
			rec := h.do(t, http.MethodPost, path, `{"event_id":"`+evID+`","identity_id":"`+idnID+`"}`)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"unblocked"`) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
			}
			if h.features.unblockedEv != evID || h.features.unblockedID != idnID || h.features.unblockTTL != 24*time.Hour {
				t.Fatalf("MarkUnblocked nhan %q %q %v", h.features.unblockedEv, h.features.unblockedID, h.features.unblockTTL)
			}
			if len(h.repo.saved) != 1 {
				t.Fatalf("saved = %d dong, muon 1", len(h.repo.saved))
			}
			d := h.repo.saved[0]
			if d.EventID != evID || d.IdentityID != idnID || d.Action != domain.ActionAllow ||
				!slices.Equal(d.FiredRules, []string{"MANUAL_UNBLOCK"}) || d.CreatedAt.IsZero() {
				t.Fatalf("dong ghi vet = %+v", d)
			}
		})
	}
}

func TestUnblock_LoiDauVao(t *testing.T) {
	for name, body := range map[string]string{
		"json hong":         `{"event_id":`,
		"thieu identity_id": `{"event_id":"` + evID + `"}`,
		"thieu event_id":    `{"identity_id":"` + idnID + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, true)
			assertProblem(t, h.do(t, http.MethodPost, "/v1/ops/antibot/unblock", body), http.StatusBadRequest)
			if h.features.unblockedID != "" || len(h.repo.saved) != 0 {
				t.Fatal("dau vao sai ma van go chan")
			}
		})
	}
}

// Redis loi khi danh dau: 500 va khong ghi dong MANUAL_UNBLOCK (khong de vet noi "da go" khi chua go).
func TestUnblock_LoiFeatureStoreTra500VaKhongGhiVet(t *testing.T) {
	h := newHarness(t, true)
	h.features.unblockErr = errors.New("dial tcp 10.0.0.5:6379: connection refused")
	p := assertProblem(t, h.do(t, http.MethodPost, "/v1/ops/antibot/unblock",
		`{"event_id":"`+evID+`","identity_id":"`+idnID+`"}`), http.StatusInternalServerError)
	if strings.Contains(p["detail"].(string), "10.0.0.5") {
		t.Fatalf("detail lo loi noi bo: %q", p["detail"])
	}
	if len(h.repo.saved) != 0 {
		t.Fatalf("Redis loi ma van ghi %d dong vet", len(h.repo.saved))
	}
}

func TestUnblock_SaiMethodBiTuChoi(t *testing.T) {
	h := newHarness(t, true)
	if rec := h.do(t, http.MethodGet, "/v1/ops/antibot/unblock", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET unblock: status = %d, muon 405", rec.Code)
	}
}
