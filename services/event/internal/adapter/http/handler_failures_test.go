package http_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	adapterHTTP "github.com/eventflow/eventflow/services/event/internal/adapter/http"
	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

var errBoom = errors.New("pq: connection refused to 10.0.0.5")

// Moi use case tra errBoom (loi ha tang, khong phai loi nghiep vu): handler phai tra 500 chung,
// khong ro ri chi tiet loi ra client.
type boomCreate struct{}

func (boomCreate) Execute(context.Context, app.CreateEventInput) (*domain.Event, error) {
	return nil, errBoom
}

type boomUpdate struct{}

func (boomUpdate) Execute(context.Context, app.UpdateEventInput) (*domain.Event, error) {
	return nil, errBoom
}

type boomGet struct{}

func (boomGet) GetByID(context.Context, uuid.UUID) (*domain.Event, error) { return nil, errBoom }
func (boomGet) GetBySlug(context.Context, string) (*domain.Event, error)  { return nil, errBoom }
func (boomGet) ListPublic(context.Context, int) ([]*domain.Event, error)  { return nil, errBoom }
func (boomGet) ListByOrganizer(context.Context, uuid.UUID) ([]*domain.Event, error) {
	return nil, errBoom
}

type boomTiers struct{}

func (boomTiers) AddTier(context.Context, app.AddTierInput) (*domain.TicketTier, error) {
	return nil, errBoom
}
func (boomTiers) UpdateTierQuota(context.Context, app.UpdateTierQuotaInput) (*domain.TicketTier, error) {
	return nil, errBoom
}

type boomTransition struct{}

func (boomTransition) SubmitForReview(context.Context, uuid.UUID, uuid.UUID) (*domain.Event, error) {
	return nil, errBoom
}
func (boomTransition) Approve(context.Context, uuid.UUID, time.Time) (*domain.Event, error) {
	return nil, errBoom
}
func (boomTransition) Reject(context.Context, uuid.UUID) (*domain.Event, error) { return nil, errBoom }
func (boomTransition) Publish(context.Context, uuid.UUID, time.Time) (*domain.Event, error) {
	return nil, errBoom
}
func (boomTransition) CloseSale(context.Context, uuid.UUID, time.Time, string) (*domain.Event, error) {
	return nil, errBoom
}
func (boomTransition) Cancel(context.Context, uuid.UUID, uuid.UUID) (*domain.Event, error) {
	return nil, errBoom
}

type boomAI struct{}

func (boomAI) Execute(context.Context, app.HandleAiVerdictInput) (*domain.Event, *domain.ModerationReview, error) {
	return nil, nil, errBoom
}

type boomQueue struct{}

func (boomQueue) Execute(context.Context) ([]*app.ModerationQueueItem, error) { return nil, errBoom }

type boomModAction struct{}

func (boomModAction) Approve(context.Context, app.ModeratorApproveInput) (*domain.Event, error) {
	return nil, errBoom
}
func (boomModAction) Reject(context.Context, app.ModeratorRejectInput) (*domain.Event, error) {
	return nil, errBoom
}

type boomPrewarm struct{}

func (boomPrewarm) Execute(context.Context, app.GetPrewarmScheduleInput) (domain.PrewarmPlan, error) {
	return domain.PrewarmPlan{}, errBoom
}

type boomReport struct{}

func (boomReport) ComputeMetrics(context.Context, uuid.UUID) (*domain.PostSaleMetrics, error) {
	return nil, errBoom
}
func (boomReport) SaveReport(context.Context, app.SaveSaleReportInput) (*domain.SaleReport, error) {
	return nil, errBoom
}
func (boomReport) GetReport(context.Context, uuid.UUID, uuid.UUID, string) (*domain.SaleReport, error) {
	return nil, errBoom
}
func (boomReport) RequestReport(context.Context, uuid.UUID, uuid.UUID, string) (*domain.Event, error) {
	return nil, errBoom
}

func boomRouter(withModeration bool) http.Handler {
	h := adapterHTTP.NewEventHandler(boomCreate{}, boomUpdate{}, boomTiers{}, boomTransition{}, boomGet{}).
		WithPrewarm(boomPrewarm{}).WithReport(boomReport{}).
		WithIdempotency(newMemIdemStore(), nil)
	if withModeration {
		h = h.WithModeration(boomAI{}, boomQueue{}, boomModAction{})
	} else {
		h = h.WithModeration(boomAI{}, nil, nil)
	}
	return adapterHTTP.NewRouter(h)
}

type routeCase struct {
	method, path, body, role string
}

func (c routeCase) do(h http.Handler, id uuid.UUID) *httptest.ResponseRecorder {
	req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
	if c.role != "" {
		req = as(req, id, c.role)
	}
	if (c.method == http.MethodPost || c.method == http.MethodPut) && !strings.HasPrefix(c.path, "/internal/") {
		req = withIdemKey(req, "k-fail-"+uuid.NewString())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandlers_LoiHaTangTra500KhongLoChiTiet(t *testing.T) {
	ev, tier := uuid.NewString(), uuid.NewString()
	base := "/api/v1/events/" + ev
	cases := []routeCase{
		{"POST", "/api/v1/events", `{}`, "organizer"},
		{"PUT", base, `{}`, "organizer"},
		{"POST", base + "/tiers", `{}`, "organizer"},
		{"PUT", base + "/tiers/" + tier, `{}`, "organizer"},
		{"POST", base + "/submit", ``, "organizer"},
		{"POST", base + "/cancel", ``, "organizer"},
		{"POST", base + "/approve", ``, "moderator"},
		{"POST", base + "/reject", `{"reason":"vi pham"}`, "moderator"},
		{"POST", base + "/publish", ``, "ops"},
		{"POST", base + "/close", ``, "ops"},
		{"GET", "/api/v1/events/public", ``, ""},
		{"GET", base, ``, ""},
		{"GET", "/api/v1/events/slug/mot-slug", ``, ""},
		{"GET", "/api/v1/events", ``, "organizer"},
		{"GET", "/api/v1/events?organizer_id=" + uuid.NewString(), ``, "ops"},
		{"GET", base + "/report", ``, "ops"},
		{"POST", base + "/report", ``, "ops"},
		{"PATCH", "/internal/v1/events/" + ev + "/ai-verdict", `{"score":0.5,"verdict":"NEEDS_HUMAN"}`, ""},
		{"GET", "/internal/v1/events/prewarm-schedule", ``, ""},
		{"GET", "/internal/v1/events/" + ev + "/report-metrics", ``, ""},
		{"POST", "/internal/v1/events/" + ev + "/sale-reports", `{"metrics":{},"narrative":"n"}`, ""},
	}
	for _, withMod := range []bool{false, true} {
		h := boomRouter(withMod)
		for _, c := range cases {
			rec := c.do(h, uuid.New())
			if rec.Code != http.StatusInternalServerError {
				t.Errorf("mod=%v %s %s: status %d, muon 500 (%s)", withMod, c.method, c.path, rec.Code, rec.Body)
				continue
			}
			if strings.Contains(rec.Body.String(), "10.0.0.5") {
				t.Errorf("%s %s ro ri chi tiet loi ha tang: %s", c.method, c.path, rec.Body)
			}
		}
	}
}

func TestHandlers_LoiHaTangHangDoiKiemDuyet(t *testing.T) {
	rec := routeCase{"GET", "/api/v1/moderation/queue", "", "moderator"}.do(boomRouter(true), uuid.New())
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, muon 500", rec.Code)
	}
	// Chua gan use case hang doi -> mang rong, khong phai loi.
	rec = routeCase{"GET", "/api/v1/moderation/queue", "", "moderator"}.do(boomRouter(false), uuid.New())
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("status %d body %q, muon 200 []", rec.Code, rec.Body)
	}
}

func TestHandlers_UUIDHongTra400(t *testing.T) {
	bad := "/api/v1/events/khong-phai-uuid"
	ok := uuid.NewString()
	cases := []routeCase{
		{"PUT", bad, `{}`, "organizer"},
		{"POST", bad + "/tiers", `{}`, "organizer"},
		{"PUT", bad + "/tiers/" + ok, `{}`, "organizer"},
		{"PUT", "/api/v1/events/" + ok + "/tiers/hong", `{}`, "organizer"},
		{"POST", bad + "/submit", ``, "organizer"},
		{"POST", bad + "/cancel", ``, "organizer"},
		{"POST", bad + "/approve", ``, "moderator"},
		{"POST", bad + "/reject", ``, "moderator"},
		{"POST", bad + "/publish", ``, "ops"},
		{"POST", bad + "/close", ``, "ops"},
		{"GET", bad, ``, ""},
		{"GET", bad + "/report", ``, "ops"},
		{"POST", bad + "/report", ``, "ops"},
		{"PATCH", "/internal/v1/events/hong/ai-verdict", `{}`, ""},
		{"GET", "/internal/v1/events/hong/report-metrics", ``, ""},
		{"POST", "/internal/v1/events/hong/sale-reports", `{}`, ""},
		{"GET", "/api/v1/events?organizer_id=hong", ``, "ops"},
	}
	h := boomRouter(true)
	for _, c := range cases {
		if rec := c.do(h, uuid.New()); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s: status %d, muon 400 (%s)", c.method, c.path, rec.Code, rec.Body)
		}
	}
}

func TestHandlers_BodyJSONHongTra400(t *testing.T) {
	ev, tier := uuid.NewString(), uuid.NewString()
	base := "/api/v1/events/" + ev
	cases := []routeCase{
		{"POST", "/api/v1/events", `{`, "organizer"},
		{"PUT", base, `{`, "organizer"},
		{"POST", base + "/tiers", `{`, "organizer"},
		{"PUT", base + "/tiers/" + tier, `{`, "organizer"},
		{"POST", base + "/submit", `{`, "organizer"},
		{"POST", base + "/cancel", `{`, "organizer"},
		{"POST", base + "/approve", `{`, "moderator"},
		{"POST", base + "/reject", `{`, "moderator"},
		{"PATCH", "/internal/v1/events/" + ev + "/ai-verdict", `{`, ""},
		{"POST", "/internal/v1/events/" + ev + "/sale-reports", `{`, ""},
	}
	h := boomRouter(true)
	for _, c := range cases {
		if rec := c.do(h, uuid.New()); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s: status %d, muon 400 (%s)", c.method, c.path, rec.Code, rec.Body)
		}
	}
}

func TestHandlers_OrganizerIDTrongBodyLechTokenTra403(t *testing.T) {
	ev, tier := uuid.NewString(), uuid.NewString()
	base := "/api/v1/events/" + ev
	other := `"` + uuid.NewString() + `"`
	cases := []routeCase{
		{"POST", "/api/v1/events", `{"organizer_id":` + other + `}`, "organizer"},
		{"PUT", base, `{"organizer_id":` + other + `}`, "organizer"},
		{"POST", base + "/tiers", `{"organizer_id":` + other + `}`, "organizer"},
		{"PUT", base + "/tiers/" + tier, `{"organizer_id":` + other + `}`, "organizer"},
		{"POST", base + "/submit", `{"organizer_id":` + other + `}`, "organizer"},
		{"POST", base + "/cancel", `{"organizer_id":` + other + `}`, "organizer"},
		{"POST", base + "/approve", `{"moderator_id":` + other + `}`, "moderator"},
		{"POST", base + "/reject", `{"moderator_id":` + other + `}`, "moderator"},
		{"GET", "/api/v1/events?organizer_id=" + strings.Trim(other, `"`), ``, "organizer"},
	}
	h := boomRouter(true)
	for _, c := range cases {
		if rec := c.do(h, uuid.New()); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: status %d, muon 403 (%s)", c.method, c.path, rec.Code, rec.Body)
		}
	}
}

func TestHandlers_ThieuUseCaseOpsional(t *testing.T) {
	// Khong gan WithReport: GET -> 404, POST/noi bo -> 503. Khong gan ai verdict -> 501.
	h := adapterHTTP.NewRouter(adapterHTTP.NewEventHandler(boomCreate{}, boomUpdate{}, boomTiers{}, boomTransition{}, boomGet{}).
		WithIdempotency(newMemIdemStore(), nil))
	ev := uuid.NewString()
	want := map[string]int{
		"GET /api/v1/events/" + ev + "/report":              http.StatusNotFound,
		"POST /api/v1/events/" + ev + "/report":             http.StatusServiceUnavailable,
		"GET /internal/v1/events/" + ev + "/report-metrics": http.StatusServiceUnavailable,
		"POST /internal/v1/events/" + ev + "/sale-reports":  http.StatusServiceUnavailable,
		"PATCH /internal/v1/events/" + ev + "/ai-verdict":   http.StatusNotImplemented,
	}
	for k, code := range want {
		parts := strings.SplitN(k, " ", 2)
		body := `{}`
		rec := routeCase{parts[0], parts[1], body, "ops"}.do(h, uuid.New())
		if rec.Code != code {
			t.Errorf("%s: status %d, muon %d", k, rec.Code, code)
		}
	}
	// Prewarm chua gan use case: dung use case rong, tra ke hoach rong (200).
	if rec := (routeCase{"GET", "/internal/v1/events/prewarm-schedule", "", ""}).do(h, uuid.New()); rec.Code != http.StatusOK {
		t.Errorf("prewarm mac dinh: status %d", rec.Code)
	}
}

func TestHandlers_PrewarmThamSoSai(t *testing.T) {
	h := boomRouter(true)
	for _, q := range []string{"lead_seconds=abc", "lead_seconds=0", "lead_seconds=-5", "hold_seconds=xyz", "hold_seconds=-1"} {
		rec := routeCase{"GET", "/internal/v1/events/prewarm-schedule?" + q, "", ""}.do(h, uuid.New())
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, muon 400", q, rec.Code)
		}
	}
	// Tham so hop le qua use case loi -> 500 (chung to tham so da duoc doc).
	rec := routeCase{"GET", "/internal/v1/events/prewarm-schedule?lead_seconds=60&hold_seconds=0", "", ""}.do(h, uuid.New())
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("tham so hop le: status %d, muon 500", rec.Code)
	}
}
