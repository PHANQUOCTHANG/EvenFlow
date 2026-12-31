package http

import (
	"net/http"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/libs/go/otelx"
	"github.com/eventflow/eventflow/services/event/internal/domain"
)

// NewRouter dang ky route cua event-svc kem quyen theo ma tran docs/01 muc 3 (EV-114)
// va middleware Idempotency-Key (BR-O5, EV-128) cho toan bo route POST/PUT ghi du lieu.
//
// Danh tinh do gateway gan (X-Identity-Id / X-Identity-Role). Ownership (organizer chi sua su
// kien cua minh) kiem trong use case bang organizer_id lay tu token.
func NewRouter(h *EventHandler) http.Handler {
	mux := http.NewServeMux()

	httpx.Health(mux, h.readyChecks...)

	// Prometheus scrape trong mang noi bo; gateway chi dinh tuyen /api/v1/events... nen /metrics khong ra ngoai.
	mux.Handle("GET /metrics", otelx.MetricsHandler())

	// Cong khai: su kien chua duyet chi chu su kien / moderator / ops thay (canSeeUnpublished).
	mux.HandleFunc("GET /api/v1/events/public", h.ListPublicEvents)
	mux.HandleFunc("GET /api/v1/events/{id}", h.GetEventByID)
	// Go 1.22 ServeMux khong cho dang ky dong thoi "GET .../slug/{slug}" va "GET .../{id}/report"
	// vi chung giao nhau tai "/api/v1/events/slug/report". Gop qua dispatcher giu nguyen ca 2 URL.
	mux.Handle("GET /api/v1/events/{first}/{second}", h.dispatchEventSubGET())

	// Organizer: tao/sua su kien cua minh (bat buoc Idempotency-Key sau buoc kiem quyen).
	mux.Handle("POST /api/v1/events", h.requireIdempotent(h.CreateEvent, roleOrganizer))
	mux.Handle("PUT /api/v1/events/{id}", h.requireIdempotent(h.UpdateEvent, roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/image", h.requireIdempotentWithMaxBody(h.UploadEventImage, domain.MaxEventImageBytes+(1<<20), roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/image/presign", h.requireIdempotent(h.PresignEventImage, roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/tiers", h.requireIdempotent(h.AddTier, roleOrganizer))
	mux.Handle("PUT /api/v1/events/{id}/tiers/{tierId}", h.requireIdempotent(h.UpdateTierQuota, roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/submit", h.requireIdempotent(h.SubmitEvent, roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/cancel", h.requireIdempotent(h.CancelEvent, roleOrganizer))
	mux.Handle("GET /api/v1/events", h.require(h.ListOrganizerEvents, roleOrganizer, roleModerator, roleOps))

	// Moderator: duyet / tu choi / hang doi kiem duyet.
	mux.Handle("POST /api/v1/events/{id}/approve", h.requireIdempotent(h.ApproveEvent, roleModerator))
	mux.Handle("POST /api/v1/events/{id}/reject", h.requireIdempotent(h.RejectEvent, roleModerator))
	mux.Handle("GET /api/v1/moderation/queue", h.require(h.GetModerationQueue, roleModerator))

	// Mo ban (SCHEDULED -> ON_SALE) va dong ban (ON_SALE/SOLD_OUT -> CLOSED, phat ai.report.q).
	mux.Handle("POST /api/v1/events/{id}/publish", h.requireIdempotent(h.PublishEvent, roleOps))
	mux.Handle("POST /api/v1/events/{id}/close", h.requireIdempotent(h.CloseEvent, roleOps))

	// Bao cao sau ban 6 phan (EV-168): GET di qua dispatchEventSubGET; POST trigger tai day.
	mux.Handle("POST /api/v1/events/{id}/report", h.requireIdempotent(h.RequestSaleReport, roleOrganizer, roleOps))

	// EV-120 / EV-168 / EV-192: callback & du lieu noi bo. Gateway chan /internal/* tu ben ngoai.
	mux.HandleFunc("PATCH /internal/v1/events/{id}/ai-verdict", h.HandleAiVerdict)
	mux.HandleFunc("GET /internal/v1/events/prewarm-schedule", h.GetPrewarmSchedule)
	mux.HandleFunc("GET /internal/v1/events/{id}/report-metrics", h.GetReportMetrics)
	mux.HandleFunc("POST /internal/v1/events/{id}/sale-reports", h.SaveSaleReport)

	return mux
}
