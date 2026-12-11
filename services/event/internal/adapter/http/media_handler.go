package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/eventflow/eventflow/libs/go/httpx"
	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

// WithMedia gan use case upload/resize anh va presign CDN cho EventHandler (EVF-26).
func (h *EventHandler) WithMedia(uploadUC *app.UploadEventImageUseCase, presignUC *app.PresignEventImageUseCase) *EventHandler {
	h.uploadImageUC = uploadUC
	h.presignImageUC = presignUC
	return h
}

// POST /api/v1/events/{id}/image
func (h *EventHandler) UploadEventImage(w http.ResponseWriter, r *http.Request) {
	if h.uploadImageUC == nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "tinh nang tai anh chua duoc cau hinh")
		return
	}
	eventID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "event id khong hop le")
		return
	}
	c, _ := callerFrom(r.Context())

	data, err := readUploadBytes(r)
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := h.uploadImageUC.Upload(r.Context(), eventID, c.ID, data)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrEventNotFound):
			httpx.WriteProblem(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domain.ErrMediaForbidden):
			h.audit(r, c, actionAccessDeniedCrossTenant, "khong phai chu so huu su kien")
			httpx.WriteProblem(w, http.StatusForbidden, err.Error())
		case errors.Is(err, domain.ErrMediaTooLarge):
			httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, err.Error())
		case errors.Is(err, domain.ErrUnsupportedMediaType):
			httpx.WriteProblem(w, http.StatusUnsupportedMediaType, err.Error())
		case errors.Is(err, domain.ErrEmptyMedia):
			httpx.WriteProblem(w, http.StatusBadRequest, err.Error())
		default:
			httpx.WriteProblem(w, http.StatusInternalServerError, "loi xu ly anh su kien")
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(res)
}

// POST /api/v1/events/{id}/image/presign
func (h *EventHandler) PresignEventImage(w http.ResponseWriter, r *http.Request) {
	if h.presignImageUC == nil {
		httpx.WriteProblem(w, http.StatusServiceUnavailable, "tinh nang presign chua duoc cau hinh")
		return
	}
	eventID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "event id khong hop le")
		return
	}
	var req struct {
		ContentType string `json:"content_type"`
		SizeBytes   int64  `json:"size_bytes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "du lieu JSON khong hop le")
		return
	}
	c, _ := callerFrom(r.Context())

	res, err := h.presignImageUC.Execute(r.Context(), eventID, c.ID, req.ContentType, req.SizeBytes)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrEventNotFound):
			httpx.WriteProblem(w, http.StatusNotFound, err.Error())
		case errors.Is(err, domain.ErrMediaForbidden):
			h.audit(r, c, actionAccessDeniedCrossTenant, "khong phai chu so huu su kien")
			httpx.WriteProblem(w, http.StatusForbidden, err.Error())
		case errors.Is(err, domain.ErrMediaTooLarge):
			httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, err.Error())
		case errors.Is(err, domain.ErrUnsupportedMediaType):
			httpx.WriteProblem(w, http.StatusUnsupportedMediaType, err.Error())
		case errors.Is(err, domain.ErrEmptyMedia):
			httpx.WriteProblem(w, http.StatusBadRequest, err.Error())
		default:
			httpx.WriteProblem(w, http.StatusInternalServerError, "loi tao presigned URL")
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(res)
}

func readUploadBytes(r *http.Request) ([]byte, error) {
	limit := domain.MaxEventImageBytes + 1
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(domain.MaxEventImageBytes + (1 << 20)); err != nil {
			return nil, errors.New("khong doc duoc multipart form")
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			return nil, errors.New("thieu truong file trong multipart form")
		}
		defer func() { _ = f.Close() }()
		return io.ReadAll(io.LimitReader(f, limit))
	}
	return io.ReadAll(io.LimitReader(r.Body, limit))
}
