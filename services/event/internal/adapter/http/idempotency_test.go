package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/idem"
	adapterHTTP "github.com/eventflow/eventflow/services/event/internal/adapter/http"
	"github.com/eventflow/eventflow/services/event/internal/adapter/media"
	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

type memIdemRow struct {
	hash     string
	token    string
	finished bool
	res      idem.Response
}

// memIdemStore la idem.Store trong bo nho dung chung cho unit test HTTP cua event-service.
type memIdemStore struct {
	mu      sync.Mutex
	seq     int
	rows    map[string]*memIdemRow
	begins  atomic.Int64
	abandon atomic.Int64
}

func newMemIdemStore() *memIdemStore {
	return &memIdemStore{rows: make(map[string]*memIdemRow)}
}

func (m *memIdemStore) Begin(_ context.Context, req idem.Request, _, _ time.Duration) (idem.Outcome, error) {
	m.begins.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	k := req.Key + "\x00" + req.Endpoint
	row, ok := m.rows[k]
	if !ok {
		m.seq++
		tok := strconv.Itoa(m.seq)
		m.rows[k] = &memIdemRow{hash: req.Hash, token: tok}
		return idem.Outcome{State: idem.Acquired, Token: tok}, nil
	}
	if row.hash != req.Hash {
		return idem.Outcome{State: idem.Mismatch}, nil
	}
	if !row.finished {
		return idem.Outcome{State: idem.InProgress}, nil
	}
	return idem.Outcome{State: idem.Replay, Response: row.res}, nil
}

func (m *memIdemStore) Complete(_ context.Context, req idem.Request, token string, res idem.Response) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := req.Key + "\x00" + req.Endpoint
	if row, ok := m.rows[k]; ok && row.token == token {
		row.finished = true
		row.res = res
	}
	return nil
}

func (m *memIdemStore) Abandon(_ context.Context, req idem.Request, token string) error {
	m.abandon.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	k := req.Key + "\x00" + req.Endpoint
	if row, ok := m.rows[k]; ok && row.token == token {
		delete(m.rows, k)
	}
	return nil
}

func withIdemKey(req *http.Request, key string) *http.Request {
	req.Header.Set(idem.Header, key)
	return req
}

func allWriteRoutes(eventID, tierID string) []struct {
	method string
	path   string
	role   string
	body   string
} {
	base := "/api/v1/events/" + eventID
	return []struct {
		method string
		path   string
		role   string
		body   string
	}{
		{http.MethodPost, "/api/v1/events", "organizer", `{"title":"T","starts_at":"2030-01-02T00:00:00Z","sale_start_at":"2030-01-01T00:00:00Z"}`},
		{http.MethodPut, base, "organizer", `{"title":"T2","starts_at":"2030-01-02T00:00:00Z","sale_start_at":"2030-01-01T00:00:00Z"}`},
		{http.MethodPost, base + "/image", "organizer", "not-an-image"},
		{http.MethodPost, base + "/image/presign", "organizer", `{"content_type":"image/png","size_bytes":100}`},
		{http.MethodPost, base + "/tiers", "organizer", `{"name":"VIP","price_cents":1000,"quota":5}`},
		{http.MethodPut, base + "/tiers/" + tierID, "organizer", `{"new_quota":10}`},
		{http.MethodPost, base + "/submit", "organizer", `{}`},
		{http.MethodPost, base + "/cancel", "organizer", `{}`},
		{http.MethodPost, base + "/approve", "moderator", `{"note":"ok"}`},
		{http.MethodPost, base + "/reject", "moderator", `{"reason":"bad"}`},
		{http.MethodPost, base + "/publish", "ops", `{}`},
		{http.MethodPost, base + "/close", "ops", `{}`},
		{http.MethodPost, base + "/report", "ops", `{}`},
	}
}

func TestIdempotency_FailClosedWhenStoreNil(t *testing.T) {
	h := adapterHTTP.NewEventHandler(boomCreate{}, boomUpdate{}, boomTiers{}, boomTransition{}, boomGet{})
	router := adapterHTTP.NewRouter(h)
	evID, tierID := uuid.NewString(), uuid.NewString()

	for _, rt := range allWriteRoutes(evID, tierID) {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			req := httptest.NewRequest(rt.method, rt.path, strings.NewReader(rt.body))
			as(req, uuid.New(), rt.role)
			withIdemKey(req, "key-"+uuid.NewString())
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("got %d (%s), want 503 fail-closed", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestIdempotency_AllWriteRoutesRequireHeader(t *testing.T) {
	store := newMemIdemStore()
	h := adapterHTTP.NewEventHandler(boomCreate{}, boomUpdate{}, boomTiers{}, boomTransition{}, boomGet{}).
		WithIdempotency(store, nil)
	router := adapterHTTP.NewRouter(h)
	evID, tierID := uuid.NewString(), uuid.NewString()

	for _, rt := range allWriteRoutes(evID, tierID) {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			req := httptest.NewRequest(rt.method, rt.path, strings.NewReader(rt.body))
			as(req, uuid.New(), rt.role)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("missing Idempotency-Key got %d (%s), want 400", rec.Code, rec.Body.String())
			}
		})
	}
	if store.begins.Load() != 0 {
		t.Fatalf("invalid/missing header must not hit store, begins=%d", store.begins.Load())
	}
}

func TestIdempotency_AuthzRunsBeforeIdempotency(t *testing.T) {
	store := newMemIdemStore()
	repo := newTestRepo()
	audit := &fakeAuditRepo{}
	h := adapterHTTP.NewEventHandler(
		app.NewCreateEventUseCase(repo),
		app.NewUpdateEventUseCase(repo),
		app.NewManageTiersUseCase(repo),
		app.NewTransitionStateUseCase(repo),
		app.NewGetEventUseCase(repo),
	).WithAudit(audit).WithIdempotency(store, nil)
	router := adapterHTTP.NewRouter(h)

	owner := uuid.New()
	body := `{"title":"Rock","starts_at":"2030-01-02T00:00:00Z","sale_start_at":"2030-01-01T00:00:00Z"}`

	// 1. Thieu danh tinh va thieu key -> 401 (khong phai 400), store.Begin khong duoc goi.
	rec401 := httptest.NewRecorder()
	router.ServeHTTP(rec401, httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)))
	if rec401.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated got %d, want 401", rec401.Code)
	}

	// 2. Sai role va thieu key -> 403 + audit ACCESS_DENIED, store.Begin khong duoc goi.
	req403 := as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), uuid.New(), "buyer")
	rec403 := httptest.NewRecorder()
	router.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("wrong role got %d, want 403", rec403.Code)
	}
	if !hasAction(audit.logs, "ACCESS_DENIED") {
		t.Fatal("expected ACCESS_DENIED audit log")
	}
	if store.begins.Load() != 0 {
		t.Fatalf("authz rejection must not hit store, begins=%d", store.begins.Load())
	}

	// 3. Tao thanh cong bang organizer, sau do buyer/anonymous dung lai dung key do van bi 403/401.
	reqOK := withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), owner, "organizer"), "shared-key")
	recOK := httptest.NewRecorder()
	router.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusCreated {
		t.Fatalf("owner create got %d (%s), want 201", recOK.Code, recOK.Body.String())
	}
	beginsAfterCreate := store.begins.Load()

	reqReplayAnon := withIdemKey(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), "shared-key")
	recReplayAnon := httptest.NewRecorder()
	router.ServeHTTP(recReplayAnon, reqReplayAnon)
	if recReplayAnon.Code != http.StatusUnauthorized {
		t.Fatalf("anon replay got %d, want 401", recReplayAnon.Code)
	}

	reqReplayBuyer := withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), uuid.New(), "buyer"), "shared-key")
	recReplayBuyer := httptest.NewRecorder()
	router.ServeHTTP(recReplayBuyer, reqReplayBuyer)
	if recReplayBuyer.Code != http.StatusForbidden {
		t.Fatalf("buyer replay got %d, want 403", recReplayBuyer.Code)
	}
	if store.begins.Load() != beginsAfterCreate {
		t.Fatalf("unauthorized replay must not hit store")
	}
}

type countingCreateUC struct {
	calls atomic.Int64
	err   error
}

func (c *countingCreateUC) Execute(_ context.Context, in app.CreateEventInput) (*domain.Event, error) {
	c.calls.Add(1)
	if c.err != nil {
		return nil, c.err
	}
	return domain.NewEvent(in.OrganizerID, "ev-"+strconv.FormatInt(c.calls.Load(), 10), in.Title, in.Description, in.Venue, in.StartsAt, in.SaleStartAt, in.SaleEndAt)
}

func TestIdempotency_ReplayMismatchInProgressAndAbandon(t *testing.T) {
	store := newMemIdemStore()
	createUC := &countingCreateUC{}
	h := adapterHTTP.NewEventHandler(createUC, boomUpdate{}, boomTiers{}, boomTransition{}, boomGet{}).
		WithIdempotency(store, nil)
	router := adapterHTTP.NewRouter(h)

	owner := uuid.New()
	other := uuid.New()
	body := `{"title":"Concert","starts_at":"2030-01-02T00:00:00Z","sale_start_at":"2030-01-01T00:00:00Z"}`

	// Replay: dung status, body, header Idempotent-Replayed: true, use case chi chay 1 lan.
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), owner, "organizer"), "k-replay"))
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), owner, "organizer"), "k-replay"))

	if rec1.Code != http.StatusCreated || rec2.Code != http.StatusCreated {
		t.Fatalf("got %d and %d, want 201", rec1.Code, rec2.Code)
	}
	if rec2.Body.String() != rec1.Body.String() {
		t.Fatalf("replayed body mismatch:\n1: %s\n2: %s", rec1.Body.String(), rec2.Body.String())
	}
	if rec2.Header().Get(idem.ReplayedHeader) != "true" {
		t.Fatalf("missing %s header", idem.ReplayedHeader)
	}
	if createUC.calls.Load() != 1 {
		t.Fatalf("use case ran %d times, want 1", createUC.calls.Load())
	}

	// Mismatch body -> 422
	recBodyMis := httptest.NewRecorder()
	router.ServeHTTP(recBodyMis, withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(`{"title":"Other","starts_at":"2030-01-02T00:00:00Z","sale_start_at":"2030-01-01T00:00:00Z"}`)), owner, "organizer"), "k-replay"))
	if recBodyMis.Code != http.StatusUnprocessableEntity || !strings.Contains(recBodyMis.Body.String(), idem.ProblemKeyReused) {
		t.Fatalf("body mismatch got %d: %s", recBodyMis.Code, recBodyMis.Body.String())
	}

	// Mismatch identity -> 422
	recOrgMis := httptest.NewRecorder()
	router.ServeHTTP(recOrgMis, withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), other, "organizer"), "k-replay"))
	if recOrgMis.Code != http.StatusUnprocessableEntity || !strings.Contains(recOrgMis.Body.String(), idem.ProblemKeyReused) {
		t.Fatalf("identity mismatch got %d: %s", recOrgMis.Code, recOrgMis.Body.String())
	}

	// InProgress -> 409 + Retry-After: 1
	reqIP := withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), owner, "organizer"), "k-inprog")
	hIP := adapterHTTP.NewEventHandler(createUC, boomUpdate{}, boomTiers{}, boomTransition{}, boomGet{}).
		WithIdempotency(alwaysInProgressStore{}, nil)
	recIP := httptest.NewRecorder()
	adapterHTTP.NewRouter(hIP).ServeHTTP(recIP, reqIP)
	if recIP.Code != http.StatusConflict || recIP.Header().Get("Retry-After") != "1" || !strings.Contains(recIP.Body.String(), idem.ProblemInProgress) {
		t.Fatalf("in-progress got %d retry=%q body=%s", recIP.Code, recIP.Header().Get("Retry-After"), recIP.Body.String())
	}

	// 5xx -> Abandon key so retry runs use case again
	createUC.err = errors.New("db down")
	recErr := httptest.NewRecorder()
	router.ServeHTTP(recErr, withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), owner, "organizer"), "k-500"))
	if recErr.Code != http.StatusInternalServerError {
		t.Fatalf("got %d, want 500", recErr.Code)
	}
	if store.abandon.Load() != 1 {
		t.Fatalf("expected 5xx to abandon key, abandon=%d", store.abandon.Load())
	}
	createUC.err = nil
	recRetry := httptest.NewRecorder()
	router.ServeHTTP(recRetry, withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body)), owner, "organizer"), "k-500"))
	if recRetry.Code != http.StatusCreated {
		t.Fatalf("retry after 500 got %d (%s), want 201", recRetry.Code, recRetry.Body.String())
	}
	if recRetry.Header().Get(idem.ReplayedHeader) != "" {
		t.Fatal("retry after 500 must execute fresh, not replay")
	}
}

type alwaysInProgressStore struct{}

func (alwaysInProgressStore) Begin(context.Context, idem.Request, time.Duration, time.Duration) (idem.Outcome, error) {
	return idem.Outcome{State: idem.InProgress}, nil
}
func (alwaysInProgressStore) Complete(context.Context, idem.Request, string, idem.Response) error {
	return nil
}
func (alwaysInProgressStore) Abandon(context.Context, idem.Request, string) error { return nil }

func TestIdempotency_UploadImageLargerThanDefaultMaxBody(t *testing.T) {
	repo := newTestRepo()
	orgID := uuid.New()
	ev, _ := domain.NewEvent(orgID, "ev-big-img", "Big Image", "Desc", "HCM", time.Now().Add(48*time.Hour), time.Now().Add(24*time.Hour), nil)
	_ = repo.Create(context.Background(), ev)

	storage := media.NewCDNObjectStorage("https://cdn.eventflow.test", "https://s3.eventflow.test", []byte("k"))
	resizer := media.NewStdImageResizer()
	store := newMemIdemStore()
	h := adapterHTTP.NewEventHandler(
		app.NewCreateEventUseCase(repo),
		app.NewUpdateEventUseCase(repo),
		app.NewManageTiersUseCase(repo),
		app.NewTransitionStateUseCase(repo),
		app.NewGetEventUseCase(repo),
	).WithMedia(
		app.NewUploadEventImageUseCase(repo, storage, resizer),
		app.NewPresignEventImageUseCase(repo, storage),
	).WithIdempotency(store, nil)
	router := adapterHTTP.NewRouter(h)

	// Tao PNG hop le roi dem them byte cuoi file de vuot nguong mac dinh 1 MiB cua idem.
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	payload := append(buf.Bytes(), bytes.Repeat([]byte{0}, 1200*1024)...)

	req1 := withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events/"+ev.ID.String()+"/image", bytes.NewReader(payload)), orgID, "organizer"), "k-big-img")
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusCreated {
		t.Fatalf("upload >1MiB got %d (%s), want 201", rec1.Code, rec1.Body.String())
	}

	req2 := withIdemKey(as(httptest.NewRequest(http.MethodPost, "/api/v1/events/"+ev.ID.String()+"/image", bytes.NewReader(payload)), orgID, "organizer"), "k-big-img")
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusCreated || rec2.Header().Get(idem.ReplayedHeader) != "true" {
		t.Fatalf("replay >1MiB got %d replayed=%q", rec2.Code, rec2.Header().Get(idem.ReplayedHeader))
	}

	var out map[string]any
	if err := json.Unmarshal(rec2.Body.Bytes(), &out); err != nil {
		t.Fatalf("replayed body not valid JSON: %v", err)
	}
}
