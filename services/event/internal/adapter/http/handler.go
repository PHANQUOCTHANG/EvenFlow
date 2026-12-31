package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/libs/go/idem"
	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/port"
	"github.com/google/uuid"
)

type EventHandler struct {
	createUC     app.CreateEventUseCase
	updateUC     app.UpdateEventUseCase
	tiersUC      app.ManageTiersUseCase
	transitionUC app.TransitionStateUseCase
	getUC        app.GetEventUseCase

	aiVerdictUC app.HandleAiVerdictUseCase
	modQueueUC  app.ListModerationQueueUseCase
	modActionUC app.ModeratorActionUseCase
	prewarmUC      app.GetPrewarmScheduleUseCase
	reportUC       app.SaleReportUseCase
	uploadImageUC  *app.UploadEventImageUseCase
	presignImageUC *app.PresignEventImageUseCase

	auditRepo   port.AuditLogRepository
	idemStore   idem.Store
	idemLog     *slog.Logger
	readyChecks []httpx.Check
}

// WithIdempotency gan store Idempotency-Key (BR-O5) cho moi route POST/PUT ghi du lieu.
// Neu khong goi (store == nil), cac route ghi tra 503 (fail-closed) thay vi ghi khong bao ve.
func (h *EventHandler) WithIdempotency(store idem.Store, log *slog.Logger) *EventHandler {
	h.idemStore = store
	h.idemLog = log
	return h
}

// WithAudit ghi audit_logs khi tu choi truy cap (EV-114).
func (h *EventHandler) WithAudit(repo port.AuditLogRepository) *EventHandler {
	h.auditRepo = repo
	return h
}

// WithReadiness gan danh sach kiem tra phu thuoc cho endpoint /readyz (EV-190).
func (h *EventHandler) WithReadiness(checks ...httpx.Check) *EventHandler {
	h.readyChecks = checks
	return h
}

func NewEventHandler(
	createUC app.CreateEventUseCase,
	updateUC app.UpdateEventUseCase,
	tiersUC app.ManageTiersUseCase,
	transitionUC app.TransitionStateUseCase,
	getUC app.GetEventUseCase,
) *EventHandler {
	return &EventHandler{
		createUC:     createUC,
		updateUC:     updateUC,
		tiersUC:      tiersUC,
		transitionUC: transitionUC,
		getUC:        getUC,
	}
}

// WithModeration gan cac use case lien quan den kiem duyet AI va Moderator (EV-120, EV-121).
func (h *EventHandler) WithModeration(
	aiVerdictUC app.HandleAiVerdictUseCase,
	modQueueUC app.ListModerationQueueUseCase,
	modActionUC app.ModeratorActionUseCase,
) *EventHandler {
	h.aiVerdictUC = aiVerdictUC
	h.modQueueUC = modQueueUC
	h.modActionUC = modActionUC
	return h
}

// WithPrewarm gan use case tinh cua so pre-warm cho CronJob noi bo (EV-192).
func (h *EventHandler) WithPrewarm(uc app.GetPrewarmScheduleUseCase) *EventHandler {
	h.prewarmUC = uc
	return h
}

// WithReport gan use case tinh so lieu va luu/doc bao cao sau ban 6 phan (EV-168).
func (h *EventHandler) WithReport(uc app.SaleReportUseCase) *EventHandler {
	h.reportUC = uc
	return h
}

// POST /api/v1/events
func (h *EventHandler) CreateEvent(w http.ResponseWriter, r *http.Request) {
	var req CreateEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}

	c, _ := callerFrom(r.Context())
	if !h.matchBodyID(w, r, c, "organizer_id", req.OrganizerID) {
		return
	}
	orgID := c.ID

	evt, err := h.createUC.Execute(r.Context(), app.CreateEventInput{
		OrganizerID: orgID,
		Slug:        req.Slug,
		Title:       req.Title,
		Description: req.Description,
		Venue:       req.Venue,
		StartsAt:    req.StartsAt,
		SaleStartAt: req.SaleStartAt,
		SaleEndAt:   req.SaleEndAt,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, ToEventResponse(evt))
}

// GET /api/v1/events/{id}
func (h *EventHandler) GetEventByID(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event uuid")
		return
	}

	evt, err := h.getUC.GetByID(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if c, ok := optionalCaller(r); !canSeeUnpublished(evt, c, ok) {
		h.fail(w, r, domain.ErrEventNotFound)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, ToEventResponse(evt))
}

// GET /api/v1/events/slug/{slug}
func (h *EventHandler) GetEventBySlug(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		httpx.WriteProblem(w, http.StatusBadRequest, "slug cannot be empty")
		return
	}

	evt, err := h.getUC.GetBySlug(r.Context(), slug)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if c, ok := optionalCaller(r); !canSeeUnpublished(evt, c, ok) {
		h.fail(w, r, domain.ErrEventNotFound)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, ToEventResponse(evt))
}

// publicEventsLimit la so su kien toi da trong danh sach cong khai.
const publicEventsLimit = 100

// GET /api/v1/events/public
//
// Cong khai, khong can danh tinh: su kien SCHEDULED/ON_SALE/SOLD_OUT kem tiers.
func (h *EventHandler) ListPublicEvents(w http.ResponseWriter, r *http.Request) {
	events, err := h.getUC.ListPublic(r.Context(), publicEventsLimit)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	resp := make([]EventResponse, len(events))
	for i, e := range events {
		resp[i] = ToEventResponse(e)
	}

	httpx.WriteJSON(w, http.StatusOK, map[string][]EventResponse{"events": resp})
}

// GET /api/v1/events[?organizer_id={id}]
//
// Organizer: luon la su kien cua chinh minh (organizer_id khac -> 403). Moderator/Ops: bat buoc
// chi dinh organizer_id.
func (h *EventHandler) ListOrganizerEvents(w http.ResponseWriter, r *http.Request) {
	c, _ := callerFrom(r.Context())
	orgIDStr := r.URL.Query().Get("organizer_id")

	var orgID uuid.UUID
	if c.Role == roleOrganizer {
		if !h.matchBodyID(w, r, c, "organizer_id", orgIDStr) {
			return
		}
		orgID = c.ID
	} else {
		if orgIDStr == "" {
			httpx.WriteProblem(w, http.StatusBadRequest, "query parameter organizer_id is required")
			return
		}
		var err error
		if orgID, err = uuid.Parse(orgIDStr); err != nil {
			httpx.WriteProblem(w, http.StatusBadRequest, "invalid organizer_id uuid")
			return
		}
	}

	events, err := h.getUC.ListByOrganizer(r.Context(), orgID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	resp := make([]EventResponse, len(events))
	for i, e := range events {
		resp[i] = ToEventResponse(e)
	}

	httpx.WriteJSON(w, http.StatusOK, resp)
}

// PUT /api/v1/events/{id}
func (h *EventHandler) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}

	var req UpdateEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}

	c, _ := callerFrom(r.Context())
	if !h.matchBodyID(w, r, c, "organizer_id", req.OrganizerID) {
		return
	}
	orgID := c.ID

	evt, err := h.updateUC.Execute(r.Context(), app.UpdateEventInput{
		EventID:     evtID,
		OrganizerID: orgID,
		Title:       req.Title,
		Description: req.Description,
		Venue:       req.Venue,
		StartsAt:    req.StartsAt,
		SaleStartAt: req.SaleStartAt,
		SaleEndAt:   req.SaleEndAt,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, ToEventResponse(evt))
}

// POST /api/v1/events/{id}/tiers
func (h *EventHandler) AddTier(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}

	var req AddTierRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}

	c, _ := callerFrom(r.Context())
	if !h.matchBodyID(w, r, c, "organizer_id", req.OrganizerID) {
		return
	}
	orgID := c.ID

	tier, err := h.tiersUC.AddTier(r.Context(), app.AddTierInput{
		EventID:     evtID,
		OrganizerID: orgID,
		Name:        req.Name,
		PriceCents:  req.PriceCents,
		Quota:       req.Quota,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, tier)
}

// PUT /api/v1/events/{id}/tiers/{tierId} (EV-119 - BR-E3)
func (h *EventHandler) UpdateTierQuota(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}

	tierID, err := uuid.Parse(r.PathValue("tierId"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid tier_id uuid")
		return
	}

	var req UpdateTierQuotaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}

	c, _ := callerFrom(r.Context())
	if !h.matchBodyID(w, r, c, "organizer_id", req.OrganizerID) {
		return
	}
	orgID := c.ID

	tier, err := h.tiersUC.UpdateTierQuota(r.Context(), app.UpdateTierQuotaInput{
		EventID:     evtID,
		OrganizerID: orgID,
		TierID:      tierID,
		NewQuota:    req.NewQuota,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, tier)
}

// POST /api/v1/events/{id}/submit (EV-117 - BR-E1 & EV-120)
func (h *EventHandler) SubmitEvent(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}

	var req struct {
		OrganizerID string `json:"organizer_id"`
	}
	if err := decodeOptional(r, &req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}

	c, _ := callerFrom(r.Context())
	if !h.matchBodyID(w, r, c, "organizer_id", req.OrganizerID) {
		return
	}
	orgID := c.ID

	evt, err := h.transitionUC.SubmitForReview(r.Context(), evtID, orgID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, ToEventResponse(evt))
}

// POST /api/v1/events/{id}/approve (EV-118 - BR-E2 & EV-121)
func (h *EventHandler) ApproveEvent(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}

	var req ModeratorApproveRequest
	if err := decodeOptional(r, &req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}
	c, _ := callerFrom(r.Context())
	if !h.matchBodyID(w, r, c, "moderator_id", req.ModeratorID) {
		return
	}

	var evt *domain.Event
	if h.modActionUC != nil {
		evt, err = h.modActionUC.Approve(r.Context(), app.ModeratorApproveInput{
			EventID:     evtID,
			ModeratorID: c.ID,
			Note:        req.Note,
		})
	} else {
		evt, err = h.transitionUC.Approve(r.Context(), evtID, time.Now().UTC())
	}

	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, ToEventResponse(evt))
}

// POST /api/v1/events/{id}/reject (EV-121 - BR-E5)
func (h *EventHandler) RejectEvent(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}

	var req ModeratorRejectRequest
	if err := decodeOptional(r, &req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}
	c, _ := callerFrom(r.Context())
	if !h.matchBodyID(w, r, c, "moderator_id", req.ModeratorID) {
		return
	}

	var evt *domain.Event
	// Co ModeratorActionUseCase thi luon dung no: bat buoc ly do (BR-E5) va ghi audit.
	if h.modActionUC != nil {
		evt, err = h.modActionUC.Reject(r.Context(), app.ModeratorRejectInput{
			EventID:     evtID,
			ModeratorID: c.ID,
			Reason:      req.Reason,
		})
	} else {
		evt, err = h.transitionUC.Reject(r.Context(), evtID)
	}

	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, ToEventResponse(evt))
}

// POST /api/v1/events/{id}/publish
func (h *EventHandler) PublishEvent(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}

	evt, err := h.transitionUC.Publish(r.Context(), evtID, time.Now().UTC())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, ToEventResponse(evt))
}

// POST /api/v1/events/{id}/cancel
func (h *EventHandler) CancelEvent(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}

	var req struct {
		OrganizerID string `json:"organizer_id"`
	}
	if err := decodeOptional(r, &req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}

	c, _ := callerFrom(r.Context())
	if !h.matchBodyID(w, r, c, "organizer_id", req.OrganizerID) {
		return
	}
	orgID := c.ID

	evt, err := h.transitionUC.Cancel(r.Context(), evtID, orgID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, ToEventResponse(evt))
}

// PATCH /internal/v1/events/{id}/ai-verdict (EV-120 callback noi bo tu ai-worker)
func (h *EventHandler) HandleAiVerdict(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}

	var req AiVerdictRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if h.aiVerdictUC == nil {
		httpx.WriteProblem(w, http.StatusNotImplemented, "ai verdict use case not configured")
		return
	}

	evt, _, err := h.aiVerdictUC.Execute(r.Context(), app.HandleAiVerdictInput{
		EventID: evtID,
		Score:   req.Score,
		Verdict: req.Verdict,
		Reasons: req.Reasons,
		Axes:    req.Axes,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status": evt.Status,
	})
}

// GET /api/v1/moderation/queue (EV-121 hang doi cho Moderator)
func (h *EventHandler) GetModerationQueue(w http.ResponseWriter, r *http.Request) {
	if h.modQueueUC == nil {
		httpx.WriteJSON(w, http.StatusOK, []any{})
		return
	}

	items, err := h.modQueueUC.Execute(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	if items == nil {
		items = []*app.ModerationQueueItem{}
	}

	httpx.WriteJSON(w, http.StatusOK, items)
}

// GET /internal/v1/events/prewarm-schedule (EV-192 — noi bo cho CronJob pre-warm)
func (h *EventHandler) GetPrewarmSchedule(w http.ResponseWriter, r *http.Request) {
	lead := domain.DefaultPrewarmLead
	if raw := strings.TrimSpace(r.URL.Query().Get("lead_seconds")); raw != "" {
		sec, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || sec <= 0 {
			httpx.WriteProblem(w, http.StatusBadRequest, "invalid lead_seconds")
			return
		}
		lead = time.Duration(sec) * time.Second
	}

	hold := domain.DefaultPrewarmHold
	if raw := strings.TrimSpace(r.URL.Query().Get("hold_seconds")); raw != "" {
		sec, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || sec < 0 {
			httpx.WriteProblem(w, http.StatusBadRequest, "invalid hold_seconds")
			return
		}
		hold = time.Duration(sec) * time.Second
	}

	uc := h.prewarmUC
	if uc == nil {
		uc = app.NewGetPrewarmScheduleUseCase(nil)
	}

	plan, err := uc.Execute(r.Context(), app.GetPrewarmScheduleInput{
		Now:  time.Now().UTC(),
		Lead: lead,
		Hold: hold,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, plan)
}

// dispatchEventSubGET dinh tuyen /api/v1/events/slug/{slug} va /api/v1/events/{id}/report ma khong xung dot ServeMux.
func (h *EventHandler) dispatchEventSubGET() http.Handler {
	reportHandler := h.require(h.GetSaleReport, roleOrganizer, roleModerator, roleOps)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first := r.PathValue("first")
		second := r.PathValue("second")
		if first == "slug" {
			r.SetPathValue("slug", second)
			h.GetEventBySlug(w, r)
			return
		}
		if second == "report" {
			r.SetPathValue("id", first)
			reportHandler.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}

// POST /api/v1/events/{id}/close (EV-168: Ops dong ban va phat job ai.report.q)
func (h *EventHandler) CloseEvent(w http.ResponseWriter, r *http.Request) {
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}
	c, _ := callerFrom(r.Context())
	evt, err := h.transitionUC.CloseSale(r.Context(), evtID, time.Now().UTC(), c.Role+":"+c.ID.String())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToEventResponse(evt))
}

// GET /api/v1/events/{id}/report (EV-168: Organizer chi xem su kien cua minh; Moderator/Ops xem het)
func (h *EventHandler) GetSaleReport(w http.ResponseWriter, r *http.Request) {
	if h.reportUC == nil {
		httpx.WriteProblem(w, http.StatusNotFound, domain.ErrSaleReportNotFound.Error())
		return
	}
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}
	c, _ := callerFrom(r.Context())
	rep, err := h.reportUC.GetReport(r.Context(), evtID, c.ID, c.Role)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

// POST /api/v1/events/{id}/report (EV-168: Organizer/Ops yeu cau sinh lai bao cao sau ban)
func (h *EventHandler) RequestSaleReport(w http.ResponseWriter, r *http.Request) {
	if h.reportUC == nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "report usecase not configured")
		return
	}
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}
	c, _ := callerFrom(r.Context())
	evt, err := h.reportUC.RequestReport(r.Context(), evtID, c.ID, c.Role)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
		"status":   "queued",
		"event_id": evt.ID,
	})
}

// GET /internal/v1/events/{id}/report-metrics (EV-168 — noi bo cho ai-worker lay so lieu SQL)
func (h *EventHandler) GetReportMetrics(w http.ResponseWriter, r *http.Request) {
	if h.reportUC == nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "report usecase not configured")
		return
	}
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}
	m, err := h.reportUC.ComputeMetrics(r.Context(), evtID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, m)
}

// POST /internal/v1/events/{id}/sale-reports (EV-168 — callback tu ai-worker luu bao cao)
func (h *EventHandler) SaveSaleReport(w http.ResponseWriter, r *http.Request) {
	if h.reportUC == nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "report usecase not configured")
		return
	}
	evtID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid event_id uuid")
		return
	}
	var req struct {
		Metrics     json.RawMessage `json:"metrics"`
		Narrative   string          `json:"narrative"`
		Model       string          `json:"model"`
		GeneratedAt time.Time       `json:"generated_at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "invalid request body")
		return
	}
	rep, err := h.reportUC.SaveReport(r.Context(), app.SaveSaleReportInput{
		EventID:     evtID,
		Metrics:     req.Metrics,
		Narrative:   req.Narrative,
		Model:       req.Model,
		GeneratedAt: req.GeneratedAt,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, rep)
}

// decodeOptional doc JSON body; body rong khong phai loi (truong trong body da tuy chon).
func decodeOptional(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func handleDomainError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrEventNotFound) ||
		errors.Is(err, domain.ErrTierNotFound) ||
		errors.Is(err, domain.ErrModReviewNotFound) ||
		errors.Is(err, domain.ErrSaleReportNotFound):
		httpx.WriteProblem(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrUnauthorizedOrganizer):
		httpx.WriteProblem(w, http.StatusForbidden, err.Error())
	case errors.Is(err, domain.ErrNoValidTicketTiers) ||
		errors.Is(err, domain.ErrSaleStartTimeTooEarly) ||
		errors.Is(err, domain.ErrCannotReduceQuotaOnSale) ||
		errors.Is(err, domain.ErrInvalidStateTransition) ||
		errors.Is(err, domain.ErrDuplicateTierName) ||
		errors.Is(err, domain.ErrEventNotEditable) ||
		errors.Is(err, domain.ErrInvalidTitle) ||
		errors.Is(err, domain.ErrInvalidEventDates) ||
		errors.Is(err, domain.ErrInvalidQuota) ||
		errors.Is(err, domain.ErrInvalidPrice) ||
		errors.Is(err, domain.ErrRejectReasonRequired) ||
		errors.Is(err, domain.ErrInvalidAiScore) ||
		strings.Contains(err.Error(), "reason is required"):
		httpx.WriteProblem(w, http.StatusUnprocessableEntity, err.Error())
	default:
		slog.ErrorContext(r.Context(), "loi xu ly request event", "route", r.Pattern, "err", err)
		httpx.WriteProblem(w, http.StatusInternalServerError, "internal error, please retry")
	}
}
