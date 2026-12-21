// Package proxy la loi cua gateway: bang route, xac thuc access token, gan danh tinh, gioi han
// toc do va chuyen tiep toi service phia sau.
package proxy

import (
	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/services/gateway/internal/config"
)

// Access la muc bao ve cua mot route.
type Access int

const (
	// Public: khong can token. Token hop le (neu co) van duoc gan danh tinh; token hong bi bo
	// qua nhu khach vang lai (vd trang chi tiet su kien khi token vua het han).
	Public Access = iota
	// Authenticated: bat buoc access token hop le.
	Authenticated
	// Blocked: khong bao gio chuyen tiep (route noi bo, metric, admin). Tra 404 de khong lo
	// su ton tai cua route.
	Blocked
)

// Route mo ta mot nhom duong dan. Pattern theo cu phap http.ServeMux (Go 1.22+).
type Route struct {
	Pattern  string
	Upstream string
	Access   Access
	Roles    []string       // rong = moi role da dang nhap
	Rate     string         // lop gioi han toc do (config.Rate*)
	Priority httpx.Priority // muc uu tien khi load shedding (EV-193)
	IsStream bool           // ket noi SSE dai han: khong tinh vao bo dem in-flight ngan han
}

// Routes la bang dinh tuyen DUY NHAT cua gateway. Gateway chi kiem phan "ai" (xac thuc) va cac
// route chi danh cho mot role ro rang; quyen chi tiet (chu su kien, trang thai) van do service
// tu kiem (EV-114).
func Routes() []Route {
	return []Route{
		// Identity: dang ky, dang nhap, OTP, refresh. /me va /logout-all do identity tu xac minh
		// token (Authorization duoc chuyen nguyen).
		{Pattern: "/api/v1/auth/", Upstream: config.Identity, Access: Public, Rate: config.RateAuth, Priority: httpx.PriorityHigh},

		// Event: xem chi tiet cong khai (uu tien thap -> shed truoc khi qua tai); tao/sua/nop duyet/duyet.
		// Danh sach cong khai (SCHEDULED/ON_SALE/SOLD_OUT); khai bao ro du {id} cung khop.
		{Pattern: "GET /api/v1/events/public", Upstream: config.Event, Access: Public, Rate: config.RateDefault, Priority: httpx.PriorityLow},
		{Pattern: "GET /api/v1/events/{id}", Upstream: config.Event, Access: Public, Rate: config.RateDefault, Priority: httpx.PriorityLow},
		{Pattern: "GET /api/v1/events/slug/{slug}", Upstream: config.Event, Access: Public, Rate: config.RateDefault, Priority: httpx.PriorityLow},
		{Pattern: "/api/v1/events", Upstream: config.Event, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "/api/v1/events/", Upstream: config.Event, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "/api/v1/moderation/", Upstream: config.Event, Access: Authenticated, Roles: []string{"moderator"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},

		// Phong cho: queue/status la muc Critical (EV-193 AC-1); poll status giu lop rate rieng (BR-Q4).
		{Pattern: "GET /v1/events/{eventID}/queue/status", Upstream: config.Waitingroom, Access: Authenticated, Rate: config.RateQueuePoll, Priority: httpx.PriorityCritical},
		{Pattern: "GET /v1/events/{eventID}/queue/stream", Upstream: config.Waitingroom, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityHigh, IsStream: true},
		// Waitlist (EVF-59, BR-Q6): uu tien Normal de khong tranh tai voi duong queue/status luc dinh.
		{Pattern: "POST /v1/events/{eventID}/queue/waitlist", Upstream: config.Waitingroom, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "/v1/events/{eventID}/queue/", Upstream: config.Waitingroom, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityHigh},

		// Ticketing: giu ghe, don hang va ve uu tien High; tra cuu phu uu tien Low.
		{Pattern: "/v1/events/{eventID}/holds", Upstream: config.Ticketing, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityHigh},
		{Pattern: "/v1/events/{eventID}/purchase-limit", Upstream: config.Ticketing, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityLow},
		{Pattern: "/v1/orders/", Upstream: config.Ticketing, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityHigh},
		{Pattern: "/v1/holds/", Upstream: config.Ticketing, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityHigh},
		// Muc con ve cong khai (khong lo so chinh xac); ticketing gom request va dat Cache-Control.
		{Pattern: "GET /v1/events/{eventID}/availability", Upstream: config.Ticketing, Access: Public, Rate: config.RateDefault, Priority: httpx.PriorityLow},
		// Check-in doi trang thai ve: chi nhan vien van hanh (ops), con lai khach chi duoc /verify.
		{Pattern: "POST /v1/tickets/check-in", Upstream: config.Ticketing, Access: Authenticated, Roles: []string{"ops"}, Rate: config.RateDefault, Priority: httpx.PriorityHigh},
		{Pattern: "/v1/tickets/", Upstream: config.Ticketing, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityHigh},

		// Payment. Webhook cong khai la muc Critical (EV-193 AC-1); tao/xem thanh toan uu tien High.
		{Pattern: "/v1/events/{eventID}/payments", Upstream: config.Payment, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityHigh},
		{Pattern: "/v1/payments/webhook/", Upstream: config.Payment, Access: Public, Rate: config.RateDefault, Priority: httpx.PriorityCritical},
		{Pattern: "GET /v1/payments/methods", Upstream: config.Payment, Access: Public, Rate: config.RateDefault, Priority: httpx.PriorityLow},
		{Pattern: "/v1/payments/inbox/", Upstream: config.Payment, Access: Authenticated, Roles: []string{"ops"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "/v1/payments/reconcile", Upstream: config.Payment, Access: Authenticated, Roles: []string{"ops"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "/v1/payments/{paymentID}", Upstream: config.Payment, Access: Authenticated, Rate: config.RateDefault, Priority: httpx.PriorityHigh},

		// Tro ly AI (ai-worker): endpoint phu -> uu tien Low, shed dau tien khi qua tai (EV-193 AC-2).
		{Pattern: "/v1/events/{eventID}/assistant/", Upstream: config.Assistant, Access: Public, Rate: config.RateDefault, Priority: httpx.PriorityLow},
		{Pattern: "/v1/assistant/", Upstream: config.Assistant, Access: Public, Rate: config.RateDefault, Priority: httpx.PriorityLow},

		// Ops war room (EVF-117, EVF-60) va doanh so organizer (EVF-116). ServeMux chon pattern cu the nhat,
		// nen vi tri trong bang khong quan trong. Method khac tren cac path nay khong duoc chuyen tiep.
		{Pattern: "GET /v1/ops/events/{eventID}/queue", Upstream: config.Waitingroom, Access: Authenticated, Roles: []string{"ops"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "PUT /v1/ops/events/{eventID}/admit-override", Upstream: config.Waitingroom, Access: Authenticated, Roles: []string{"ops"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "DELETE /v1/ops/events/{eventID}/admit-override", Upstream: config.Waitingroom, Access: Authenticated, Roles: []string{"ops"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "GET /v1/ops/events/{eventID}/inventory", Upstream: config.Ticketing, Access: Authenticated, Roles: []string{"ops"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "GET /v1/ops/ai/mode", Upstream: config.Assistant, Access: Authenticated, Roles: []string{"ops"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "/v1/ops/antibot/", Upstream: config.Antibot, Access: Authenticated, Roles: []string{"ops"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "/v1/moderator/antibot/", Upstream: config.Antibot, Access: Authenticated, Roles: []string{"moderator"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},
		{Pattern: "GET /v1/organizer/events/{eventID}/sales", Upstream: config.Ticketing, Access: Authenticated, Roles: []string{"organizer"}, Rate: config.RateDefault, Priority: httpx.PriorityNormal},

		// Khong bao gio ra ngoai: callback noi bo (vd PATCH /internal/v1/events/{id}/ai-verdict),
		// metric, cong admin cua ai-worker.
		{Pattern: "/internal/", Access: Blocked},
		{Pattern: "/metrics", Access: Blocked},
		{Pattern: "/admin/", Access: Blocked},
	}
}
