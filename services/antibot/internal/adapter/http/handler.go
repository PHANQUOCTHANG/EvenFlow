package httpadapter

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/services/antibot/internal/app"
	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

type Handler struct {
	eval   *app.EvaluateJoin
	manage *app.ManageDecisions
	log    *slog.Logger
}

func NewHandler(eval *app.EvaluateJoin, manage *app.ManageDecisions, log *slog.Logger) *Handler {
	return &Handler{eval: eval, manage: manage, log: log}
}

func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /internal/v1/antibot/evaluate", h.evaluate)
	mux.HandleFunc("GET /v1/ops/antibot/decisions", h.listDecisions)
	mux.HandleFunc("GET /v1/moderator/antibot/decisions", h.listDecisions)
	mux.HandleFunc("POST /v1/ops/antibot/unblock", h.unblock)
	mux.HandleFunc("POST /v1/moderator/antibot/unblock", h.unblock)
}

type evaluateRequest struct {
	EventID        string         `json:"event_id"`
	IdentityID     string         `json:"identity_id"`
	IP             string         `json:"ip"`
	UserAgent      string         `json:"user_agent"`
	DeviceFP       string         `json:"device_fp"`
	TurnstileToken string         `json:"turnstile_token"`
	Signals        map[string]any `json:"signals"`
}

func (h *Handler) evaluate(w http.ResponseWriter, r *http.Request) {
	var req evaluateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "du lieu JSON khong hop le")
		return
	}
	res, err := h.eval.Execute(r.Context(), domain.EvaluationInput{
		EventID:        req.EventID,
		IdentityID:     req.IdentityID,
		IP:             req.IP,
		UserAgent:      req.UserAgent,
		DeviceFP:       req.DeviceFP,
		TurnstileToken: req.TurnstileToken,
		Signals:        domain.ParseSignals(req.Signals),
	})
	if err != nil {
		if errors.Is(err, app.ErrMissingEventOrIdentity) {
			httpx.WriteProblem(w, http.StatusBadRequest, err.Error())
			return
		}
		h.log.Error("danh gia antibot that bai", "err", err)
		httpx.WriteProblem(w, http.StatusInternalServerError, "khong the danh gia tin hieu")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listDecisions(w http.ResponseWriter, r *http.Request) {
	if h.manage == nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "khong co ket noi luu tru quyet dinh")
		return
	}
	eventID := r.URL.Query().Get("event_id")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.manage.ListByEvent(r.Context(), eventID, limit)
	if err != nil {
		h.log.Error("doc bot_decisions that bai", "err", err)
		httpx.WriteProblem(w, http.StatusInternalServerError, "khong doc duoc danh sach quyet dinh")
		return
	}
	if items == nil {
		items = []domain.Decision{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"decisions": items})
}

type unblockRequest struct {
	EventID    string `json:"event_id"`
	IdentityID string `json:"identity_id"`
}

func (h *Handler) unblock(w http.ResponseWriter, r *http.Request) {
	if h.manage == nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "khong co ket noi luu tru quyet dinh")
		return
	}
	var req unblockRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "du lieu JSON khong hop le")
		return
	}
	if err := h.manage.Unblock(r.Context(), req.EventID, req.IdentityID); err != nil {
		if errors.Is(err, app.ErrMissingEventOrIdentity) {
			httpx.WriteProblem(w, http.StatusBadRequest, err.Error())
			return
		}
		h.log.Error("go chan antibot that bai", "err", err)
		httpx.WriteProblem(w, http.StatusInternalServerError, "khong go chan duoc")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "unblocked"})
}
