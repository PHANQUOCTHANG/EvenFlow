package port

import (
	"context"

	"github.com/eventflow/eventflow/services/event/internal/domain"
)

// ObjectStorage luu anh da xu ly va cap URL CDN hoac presigned PUT URL (EVF-26).
type ObjectStorage interface {
	PutObject(ctx context.Context, key, contentType string, data []byte) (cdnURL string, err error)
	PresignUpload(ctx context.Context, key, contentType string, maxBytes int64) (domain.PresignedUpload, error)
}

// ImageResizer tao 3 bien the kich thuoc cho anh su kien.
type ImageResizer interface {
	ResizeVariants(data []byte, contentType string) (map[domain.VariantName][]byte, error)
}
