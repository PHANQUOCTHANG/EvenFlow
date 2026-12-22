// Package httpadapter phoi bay ticketing qua REST.
package httpadapter

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/eventflow/eventflow/libs/go/authx"
	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/services/ticketing/internal/app"
	"github.com/eventflow/eventflow/services/ticketing/internal/domain"
	"github.com/eventflow/eventflow/services/ticketing/internal/port"
)

type HoldCreator interface {
	Execute(ctx context.Context, in app.CreateHoldInput) (app.CreateHoldOutput, error)
}

// PurchaseLimitReader tra han muc mua cua mot khach (BR-O4).
type PurchaseLimitReader interface {
	Execute(ctx context.Context, eventID, identityID string) (port.PurchaseLimit, error)
}

// BotGuard evaluates behavioral and device signals before creating a hold (EV-173 / E8).
type BotGuard interface {
	Check(ctx context.Context, eventID, identityID string, signals map[string]any) (allow bool, challenge bool, err error)
}

type Handler struct {
	holds          HoldCreator
	limits         PurchaseLimitReader
	bots           BotGuard
	ticketIssuer   TicketIssuer
	ticketVerifier TicketVerifier
	ticketChecker  TicketChecker
	ticketReader   TicketReader
	orderAPI       // API don hang (EV-NEW-2), xem order_handler.go
	opsAPI         // war room Ops + doanh so organizer, xem ops_handler.go
	log            *slog.Logger

	queueSecret []byte // xac minh queue token (EV-137); rong -> tu choi tao hold (fail-closed)
	now         func() time.Time
}

// WithQueueTokens bat xac minh queue token ky HMAC o createHold (EV-137).
func (h *Handler) WithQueueTokens(secret []byte) *Handler {
	h.queueSecret = secret
	return h
}

// WithBotGuard attaches an optional fail-open anti-bot evaluator for POST /holds (EV-173).
func (h *Handler) WithBotGuard(bots BotGuard) *Handler {
	h.bots = bots
	return h
}

// Loai loi queue token. Tat ca 403: khach chua duoc vao mua ve theo nghia nay.
const (
	ProblemQueueTokenInvalid  = "/problems/queue-token-invalid"
	ProblemQueueTokenExpired  = "/problems/queue-token-expired"
	ProblemQueueTokenMismatch = "/problems/queue-token-mismatch"
	ProblemBotChallenge       = "/problems/bot-challenge"
	ProblemBotBlocked         = "/problems/bot-blocked"
)

func New(holds HoldCreator, log *slog.Logger) *Handler {
	return &Handler{holds: holds, log: log, now: time.Now}
}

// WithPurchaseLimits bat route GET han muc mua. Khong goi thi route khong duoc dang ky.
func (h *Handler) WithPurchaseLimits(l PurchaseLimitReader) *Handler {
	h.limits = l
	return h
}

// WithTickets dang ky use case phat hanh, xac thuc va xem ve (EV-133).
func (h *Handler) WithTickets(issuer TicketIssuer, verifier TicketVerifier, reader TicketReader) *Handler {
	h.ticketIssuer = issuer
	h.ticketVerifier = verifier
	h.ticketReader = reader
	return h
}

// WithCheckIn dang ky use case check-in ve (EV-135).
func (h *Handler) WithCheckIn(c TicketChecker) *Handler {
	h.ticketChecker = c
	return h
}

// Loai loi BR-O4. Cung 422 nhung client xu ly khac nhau: so luong sai thi chon lai, vuot han muc
// ca nhan thi khong mua them duoc nua.
const (
	ProblemQuantityNotAllowed = "/problems/quantity-not-allowed"
	ProblemPerIdentityLimit   = "/problems/per-identity-limit"
)

// Routes dang ky moi route da cau hinh. idempotency (BR-O5) boc cac route ghi; thieu no thi cac route do
// tu choi moi request (fail-closed) thay vi chay khong co Idempotency-Key. Route chi doc khong can no.
func (h *Handler) Routes(mux *http.ServeMux, idempotencyMW ...httpx.Middleware) {
	idempotency := idempotencyUnavailable
	if len(idempotencyMW) > 0 && idempotencyMW[0] != nil {
		idempotency = idempotencyMW[0]
	}
	mux.Handle("POST /v1/events/{eventID}/holds", idempotency(http.HandlerFunc(h.createHold)))
	h.registerOrderRoutes(mux, idempotency)
	h.registerOpsRoutes(mux) // chi doc: khong can Idempotency-Key
	if h.limits != nil {
		// Doc, khong ghi: khong can Idempotency-Key.
		mux.HandleFunc("GET /v1/events/{eventID}/purchase-limit", h.purchaseLimit)
	}
	if h.ticketIssuer != nil {
		// Phat hanh ve can Idempotency-Key chong duplicate retry (BR-O5)
		mux.Handle("POST /v1/orders/{orderID}/issue-tickets", idempotency(http.HandlerFunc(h.issueTickets)))
	}
	if h.ticketReader != nil {
		mux.HandleFunc("GET /v1/orders/{orderID}/tickets", h.listOrderTickets)
	}
	if h.ticketVerifier != nil {
		mux.HandleFunc("POST /v1/tickets/verify", h.verifyTicket)
	}
	if h.ticketChecker != nil {
		// Doi trang thai ve, nhung idempotent theo ban chat (lan hai tra 409), nen khong can Idempotency-Key.
		mux.HandleFunc("POST /v1/tickets/check-in", h.checkInTicket)
	}
}

func (h *Handler) purchaseLimit(w http.ResponseWriter, r *http.Request) {
	// Danh tinh do gateway xac minh va gan (authx.PrincipalFromHeaders).
	p, ok := authx.PrincipalFromHeaders(r.Header)
	if !ok {
		httpx.WriteProblem(w, http.StatusUnauthorized, "ban can dang nhap de xem han muc mua")
		return
	}
	out, err := h.limits.Execute(r.Context(), r.PathValue("eventID"), p.ID)
	switch {
	case err == nil:
		// Han muc doi ngay khi khach giu ghe hay thanh toan: khong cho cache dung chung.
		w.Header().Set("Cache-Control", "private, no-store")
		httpx.WriteJSON(w, http.StatusOK, out)
	case errors.Is(err, domain.ErrEventNotFound):
		httpx.WriteProblem(w, http.StatusNotFound, "su kien khong ton tai hoac chua mo ban")
	default:
		h.log.Error("doc han muc mua that bai", "err", err)
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "he thong dang ban, vui long thu lai")
	}
}

// admittedJTI xac minh X-Queue-Token va tra jti de doi chieu voi ZSET admitted. Token phai ky dung,
// con han, va thuoc dung su kien + dung nguoi + dung thiet bi dang goi: chia token cho tai khoan khac
// hay mang sang su kien khac deu bi chan o day (EV-137).
func (h *Handler) admittedJTI(w http.ResponseWriter, r *http.Request, eventID string, p authx.Principal) (string, bool) {
	if h.queueSecret == nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "chua cau hinh queue token")
		return "", false
	}
	claims, err := authx.VerifyQueueToken(h.queueSecret, r.Header.Get("X-Queue-Token"), h.now())
	switch {
	case errors.Is(err, authx.ErrExpiredQueueToken):
		httpx.WriteProblemType(w, http.StatusForbidden, ProblemQueueTokenExpired, "queue token da het han, hay vao hang cho lai")
	case err != nil:
		httpx.WriteProblemType(w, http.StatusForbidden, ProblemQueueTokenInvalid, "ban chua duoc vao mua ve, vui long quay lai phong cho")
	case !claims.Matches(eventID, p.ID, p.DeviceID):
		h.log.Warn("queue token khong khop nguoi goi khi giu ve", "event", eventID)
		httpx.WriteProblemType(w, http.StatusForbidden, ProblemQueueTokenMismatch, "queue token khong thuoc ve ban hoac thiet bi nay")
	default:
		return claims.JTI, true
	}
	return "", false
}

type createHoldRequest struct {
	TicketTypeID   string         `json:"ticket_type_id"`
	Quantity       int            `json:"quantity"`
	TurnstileToken string         `json:"turnstile_token,omitempty"`
	Signals        map[string]any `json:"signals,omitempty"`
}

func (h *Handler) createHold(w http.ResponseWriter, r *http.Request) {
	// BR-O5 (bat buoc Idempotency-Key, phat lai response cu) do middleware idem lo, xem Routes.
	p, ok := authx.PrincipalFromHeaders(r.Header)
	if !ok {
		httpx.WriteProblem(w, http.StatusUnauthorized, "ban can dang nhap de giu ve")
		return
	}
	eventID := r.PathValue("eventID")
	jti, ok := h.admittedJTI(w, r, eventID, p)
	if !ok {
		return
	}

	var req createHoldRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "body khong hop le")
		return
	}

	if h.bots != nil {
		sig := make(map[string]any, len(req.Signals)+4)
		for k, v := range req.Signals {
			sig[k] = v
		}
		sig["_ip"] = r.RemoteAddr
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			sig["_ip"] = xff
		}
		sig["_ua"] = r.UserAgent()
		sig["_device_fp"] = p.DeviceID
		if tok := req.TurnstileToken; tok != "" {
			sig["_turnstile_token"] = tok
		} else if tok := r.Header.Get("X-Turnstile-Token"); tok != "" {
			sig["_turnstile_token"] = tok
		}

		allow, challenge, err := h.bots.Check(r.Context(), eventID, p.ID, sig)
		switch {
		case err != nil:
			// Fail-open when anti-bot is degraded so legitimate buyers are not blocked.
			h.log.Error("antibot loi khi giu ve, tam thoi cho qua", "err", err)
		case challenge:
			httpx.WriteProblemType(w, http.StatusForbidden, ProblemBotChallenge, "can xac minh them truoc khi giu ve")
			return
		case !allow:
			httpx.WriteProblemType(w, http.StatusForbidden, ProblemBotBlocked, "yeu cau giu ve bi tu choi")
			return
		}
	}

	out, err := h.holds.Execute(r.Context(), app.CreateHoldInput{
		EventID:      eventID,
		TicketTypeID: req.TicketTypeID,
		IdentityID:   p.ID,
		QueueToken:   jti,
		Quantity:     req.Quantity,
	})

	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, out)
	case errors.Is(err, domain.ErrNotAdmitted):
		httpx.WriteProblem(w, http.StatusForbidden, "ban chua duoc vao mua ve, vui long quay lai phong cho")
	case errors.Is(err, domain.ErrSoldOut):
		// 409 chu khong phai 500: het ve la ket qua nghiep vu binh thuong, va
		// day la ma trang thai ma client dua vao de hien dung thong bao.
		httpx.WriteProblem(w, http.StatusConflict, "rat tiec, hang ve nay da het")
	case errors.Is(err, domain.ErrQuantityNotAllowed):
		httpx.WriteProblemType(w, http.StatusUnprocessableEntity, ProblemQuantityNotAllowed,
			"so luong ve moi don khong hop le")
	case errors.Is(err, domain.ErrPerIdentityLimit):
		httpx.WriteProblemType(w, http.StatusUnprocessableEntity, ProblemPerIdentityLimit,
			"ban da dat gioi han so ve moi nguoi cho su kien nay")
	default:
		h.log.Error("tao hold that bai", "err", err)
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "he thong dang ban, vui long thu lai")
	}
}

// idempotencyUnavailable thay the middleware Idempotency-Key khi Routes duoc goi ma khong co no.
func idempotencyUnavailable(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "chua cau hinh Idempotency-Key")
	})
}
