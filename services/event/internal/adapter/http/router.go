package http

import (
	"net/http"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/libs/go/otelx"
)

// NewRouter dang ky route cua event-svc kem quyen theo ma tran docs/01 muc 3 (EV-114).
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

	// Organizer: tao/sua su kien cua minh.
	mux.Handle("POST /api/v1/events", h.require(h.CreateEvent, roleOrganizer))
	mux.Handle("PUT /api/v1/events/{id}", h.require(h.UpdateEvent, roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/image", h.require(h.UploadEventImage, roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/image/presign", h.require(h.PresignEventImage, roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/tiers", h.require(h.AddTier, roleOrganizer))
	mux.Handle("PUT /api/v1/events/{id}/tiers/{tierId}", h.require(h.UpdateTierQuota, roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/submit", h.require(h.SubmitEvent, roleOrganizer))
	mux.Handle("POST /api/v1/events/{id}/cancel", h.require(h.CancelEvent, roleOrganizer))
	mux.Handle("GET /api/v1/events", h.require(h.ListOrganizerEvents, roleOrganizer, roleModerator, roleOps))

	// Moderator: duyet / tu choi / hang doi kiem duyet.
	mux.Handle("POST /api/v1/events/{id}/approve", h.require(h.ApproveEvent, roleModerator))
	mux.Handle("POST /api/v1/events/{id}/reject", h.require(h.RejectEvent, roleModerator))
	mux.Handle("GET /api/v1/moderation/queue", h.require(h.GetModerationQueue, roleModerator))

	// Mo ban (SCHEDULED -> ON_SALE) va dong ban (ON_SALE/SOLD_OUT -> CLOSED, phat ai.report.q).
	mux.Handle("POST /api/v1/events/{id}/publish", h.require(h.PublishEvent, roleOps))
	mux.Handle("POST /api/v1/events/{id}/close", h.require(h.CloseEvent, roleOps))

	// Bao cao sau ban 6 phan (EV-168): GET di qua dispatchEventSubGET; POST trigger tai day.
	mux.Handle("POST /api/v1/events/{id}/report", h.require(h.RequestSaleReport, roleOrganizer, roleOps))

	// EV-120 / EV-168 / EV-192: callback & du lieu noi bo. Gateway chan /internal/* tu ben ngoai.
	mux.HandleFunc("PATCH /internal/v1/events/{id}/ai-verdict", h.HandleAiVerdict)
	mux.HandleFunc("GET /internal/v1/events/prewarm-schedule", h.GetPrewarmSchedule)
	mux.HandleFunc("GET /internal/v1/events/{id}/report-metrics", h.GetReportMetrics)
	mux.HandleFunc("POST /internal/v1/events/{id}/sale-reports", h.SaveSaleReport)

	return mux
}
