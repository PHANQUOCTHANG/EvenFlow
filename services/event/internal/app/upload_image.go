package app

import (
	"context"
	"fmt"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/port"
	"github.com/google/uuid"
)

// UploadEventImageUseCase kiem tra dinh dang/dung luong, resize 3 kich thuoc va luu len storage (EVF-26).
type UploadEventImageUseCase struct {
	events  port.EventRepository
	storage port.ObjectStorage
	resizer port.ImageResizer
}

func NewUploadEventImageUseCase(events port.EventRepository, storage port.ObjectStorage, resizer port.ImageResizer) *UploadEventImageUseCase {
	return &UploadEventImageUseCase{events: events, storage: storage, resizer: resizer}
}

func (uc *UploadEventImageUseCase) Upload(ctx context.Context, eventID, organizerID uuid.UUID, data []byte) (domain.UploadImageResult, error) {
	ev, err := uc.events.GetByID(ctx, eventID)
	if err != nil {
		return domain.UploadImageResult{}, err
	}
	if ev.OrganizerID != organizerID {
		return domain.UploadImageResult{}, domain.ErrMediaForbidden
	}

	mime, ext, err := domain.DetectAndValidateImage(data)
	if err != nil {
		return domain.UploadImageResult{}, err
	}

	resized, err := uc.resizer.ResizeVariants(data, mime)
	if err != nil {
		return domain.UploadImageResult{}, err
	}

	urls := make(map[domain.VariantName]string, len(domain.EventImageVariants))
	for _, spec := range domain.EventImageVariants {
		variantBytes, ok := resized[spec.Name]
		if !ok || len(variantBytes) == 0 {
			return domain.UploadImageResult{}, fmt.Errorf("thieu bien the anh %s", spec.Name)
		}
		key := fmt.Sprintf("events/%s/%s.%s", eventID.String(), spec.Name, ext)
		cdnURL, err := uc.storage.PutObject(ctx, key, mime, variantBytes)
		if err != nil {
			return domain.UploadImageResult{}, fmt.Errorf("luu bien the %s: %w", spec.Name, err)
		}
		urls[spec.Name] = cdnURL
	}

	return domain.UploadImageResult{
		EventID:  eventID.String(),
		MIMEType: mime,
		Variants: urls,
	}, nil
}

// PresignEventImageUseCase cap presigned PUT URL upload len MinIO/S3 cho Organizer (EVF-26).
type PresignEventImageUseCase struct {
	events  port.EventRepository
	storage port.ObjectStorage
}

func NewPresignEventImageUseCase(events port.EventRepository, storage port.ObjectStorage) *PresignEventImageUseCase {
	return &PresignEventImageUseCase{events: events, storage: storage}
}

func (uc *PresignEventImageUseCase) Execute(ctx context.Context, eventID, organizerID uuid.UUID, mimeType string, sizeBytes int64) (domain.PresignedUpload, error) {
	ev, err := uc.events.GetByID(ctx, eventID)
	if err != nil {
		return domain.PresignedUpload{}, err
	}
	if ev.OrganizerID != organizerID {
		return domain.PresignedUpload{}, domain.ErrMediaForbidden
	}

	normMIME, err := domain.ValidateDeclaredMedia(mimeType, sizeBytes)
	if err != nil {
		return domain.PresignedUpload{}, err
	}
	ext := "jpg"
	if normMIME == "image/png" {
		ext = "png"
	}
	key := fmt.Sprintf("events/%s/original.%s", eventID.String(), ext)
	return uc.storage.PresignUpload(ctx, key, normMIME, sizeBytes)
}
