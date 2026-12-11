package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

type stubStorage struct {
	stored map[string][]byte
}

func (s *stubStorage) PutObject(_ context.Context, key, _ string, data []byte) (string, error) {
	s.stored[key] = data
	return "https://cdn.example.com/" + key, nil
}

func (s *stubStorage) PresignUpload(_ context.Context, key, _ string, _ int64) (domain.PresignedUpload, error) {
	return domain.PresignedUpload{
		ObjectKey: key,
		Method:    "PUT",
		UploadURL: "https://storage.example.com/" + key + "?sig=test",
		CDNURL:    "https://cdn.example.com/" + key,
		ExpiresAt: time.Now().Add(15 * time.Minute),
	}, nil
}

type stubResizer struct{}

func (stubResizer) ResizeVariants(_ []byte, _ string) (map[domain.VariantName][]byte, error) {
	return map[domain.VariantName][]byte{
		domain.VariantThumb:  {1},
		domain.VariantCard:   {2},
		domain.VariantBanner: {3},
	}, nil
}

func TestUploadAndPresignEventImage(t *testing.T) {
	repo := newFakeRepo()
	orgID := uuid.New()
	ev, _ := domain.NewEvent(orgID, "concert", "Concert", "Desc", "HN", time.Now().Add(48*time.Hour), time.Now().Add(24*time.Hour), nil)
	_ = repo.Create(context.Background(), ev)

	st := &stubStorage{stored: map[string][]byte{}}
	upUC := app.NewUploadEventImageUseCase(repo, st, stubResizer{})
	preUC := app.NewPresignEventImageUseCase(repo, st)

	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x01}

	res, err := upUC.Upload(context.Background(), ev.ID, orgID, pngBytes)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if len(res.Variants) != 3 || len(st.stored) != 3 {
		t.Fatalf("expected 3 variants stored, got %+v", res.Variants)
	}
	if _, err := upUC.Upload(context.Background(), ev.ID, uuid.New(), pngBytes); err != domain.ErrMediaForbidden {
		t.Fatalf("wrong owner got %v, want ErrMediaForbidden", err)
	}
	if _, err := preUC.Execute(context.Background(), ev.ID, orgID, "image/svg+xml", 1024); err != domain.ErrUnsupportedMediaType {
		t.Fatalf("bad mime got %v, want ErrUnsupportedMediaType", err)
	}
	pre, err := preUC.Execute(context.Background(), ev.ID, orgID, "image/jpeg", 1024)
	if err != nil || pre.Method != "PUT" || pre.UploadURL == "" {
		t.Fatalf("presign failed: %+v err=%v", pre, err)
	}
}
