package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	adapterHTTP "github.com/eventflow/eventflow/services/event/internal/adapter/http"
	"github.com/eventflow/eventflow/services/event/internal/adapter/media"
	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

func encodedTestPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEventImageEndpoints_EVF26(t *testing.T) {
	repo := newTestRepo()
	orgID := uuid.New()
	otherOrg := uuid.New()
	ev, _ := domain.NewEvent(orgID, "ev-media", "Event Media", "Desc", "HCM", time.Now().Add(48*time.Hour), time.Now().Add(24*time.Hour), nil)
	_ = repo.Create(context.Background(), ev)

	storage := media.NewCDNObjectStorage("https://cdn.eventflow.test", "https://s3.eventflow.test", []byte("k"))
	resizer := media.NewStdImageResizer()
	h := adapterHTTP.NewEventHandler(
		app.NewCreateEventUseCase(repo),
		app.NewUpdateEventUseCase(repo),
		app.NewManageTiersUseCase(repo),
		app.NewTransitionStateUseCase(repo),
		app.NewGetEventUseCase(repo),
	).WithMedia(
		app.NewUploadEventImageUseCase(repo, storage, resizer),
		app.NewPresignEventImageUseCase(repo, storage),
	).WithIdempotency(newMemIdemStore(), nil)
	r := adapterHTTP.NewRouter(h)

	t.Run("upload multipart png tao du 3 bien the CDN", func(t *testing.T) {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile("file", "poster.png")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(encodedTestPNG(t))
		_ = w.Close()

		req := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+ev.ID.String()+"/image", &body)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("X-Identity-Id", orgID.String())
		req.Header.Set("X-Identity-Role", "organizer")
		withIdemKey(req, "k-media-upload-1")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d (%s), want 201", rec.Code, rec.Body.String())
		}
		var out domain.UploadImageResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		for _, v := range []domain.VariantName{domain.VariantThumb, domain.VariantCard, domain.VariantBanner} {
			if !strings.HasPrefix(out.Variants[v], "https://cdn.eventflow.test/") {
				t.Fatalf("missing CDN URL for %s: %+v", v, out.Variants)
			}
		}
	})

	t.Run("tu choi file sai dinh dang (415) va file qua 5MiB (413)", func(t *testing.T) {
		reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+ev.ID.String()+"/image", strings.NewReader("not-an-image"))
		reqBad.Header.Set("X-Identity-Id", orgID.String())
		reqBad.Header.Set("X-Identity-Role", "organizer")
		withIdemKey(reqBad, "k-media-bad-1")
		recBad := httptest.NewRecorder()
		r.ServeHTTP(recBad, reqBad)
		if recBad.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("bad format got %d, want 415", recBad.Code)
		}

		big := make([]byte, domain.MaxEventImageBytes+10)
		big[0], big[1], big[2] = 0xFF, 0xD8, 0xFF
		reqBig := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+ev.ID.String()+"/image", bytes.NewReader(big))
		reqBig.Header.Set("X-Identity-Id", orgID.String())
		reqBig.Header.Set("X-Identity-Role", "organizer")
		withIdemKey(reqBig, "k-media-big-1")
		recBig := httptest.NewRecorder()
		r.ServeHTTP(recBig, reqBig)
		if recBig.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("oversize got %d, want 413", recBig.Code)
		}
	})

	t.Run("403 khi organizer khac upload va 200 presign", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+ev.ID.String()+"/image/presign", strings.NewReader(`{"content_type":"image/png","size_bytes":2048}`))
		req.Header.Set("X-Identity-Id", otherOrg.String())
		req.Header.Set("X-Identity-Role", "organizer")
		withIdemKey(req, "k-presign-bad-1")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("wrong org got %d, want 403", rec.Code)
		}

		reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/events/"+ev.ID.String()+"/image/presign", strings.NewReader(`{"content_type":"image/png","size_bytes":2048}`))
		reqOK.Header.Set("X-Identity-Id", orgID.String())
		reqOK.Header.Set("X-Identity-Role", "organizer")
		withIdemKey(reqOK, "k-presign-ok-1")
		recOK := httptest.NewRecorder()
		r.ServeHTTP(recOK, reqOK)
		if recOK.Code != http.StatusOK {
			t.Fatalf("presign got %d (%s), want 200", recOK.Code, recOK.Body.String())
		}
	})
}
