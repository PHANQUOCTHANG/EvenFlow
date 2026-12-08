package domain

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"
)

// MaxEventImageBytes la dung luong anh toi da cho phep (5 MiB).
const MaxEventImageBytes int64 = 5 << 20

var (
	ErrEmptyMedia           = errors.New("du lieu anh khong duoc rong")
	ErrMediaTooLarge        = errors.New("dung luong anh vuot qua 5 MiB")
	ErrUnsupportedMediaType = errors.New("dinh dang anh khong hop le (chi ho tro JPEG, PNG)")
	ErrMediaForbidden       = errors.New("chi chu su kien moi duoc tai anh cho su kien nay")
)

type VariantName string

const (
	VariantThumb  VariantName = "thumb"
	VariantCard   VariantName = "card"
	VariantBanner VariantName = "banner"
)

type VariantSpec struct {
	Name   VariantName
	Width  int
	Height int
}

// EventImageVariants dinh nghia 3 kich thuoc anh phuc vu qua CDN (EVF-26).
var EventImageVariants = []VariantSpec{
	{Name: VariantThumb, Width: 320, Height: 180},
	{Name: VariantCard, Width: 640, Height: 360},
	{Name: VariantBanner, Width: 1280, Height: 720},
}

type UploadImageResult struct {
	EventID  string                 `json:"event_id"`
	MIMEType string                 `json:"mime_type"`
	Variants map[VariantName]string `json:"variants"`
}

type PresignedUpload struct {
	ObjectKey string    `json:"object_key"`
	Method    string    `json:"method"`
	UploadURL string    `json:"upload_url"`
	CDNURL    string    `json:"cdn_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ValidateDeclaredMedia kiem tra loai va dung luong truoc khi cap presigned URL.
func ValidateDeclaredMedia(mimeType string, sizeBytes int64) (string, error) {
	if sizeBytes <= 0 {
		return "", ErrEmptyMedia
	}
	if sizeBytes > MaxEventImageBytes {
		return "", ErrMediaTooLarge
	}
	norm := strings.ToLower(strings.TrimSpace(mimeType))
	switch norm {
	case "image/jpeg", "image/jpg":
		return "image/jpeg", nil
	case "image/png":
		return "image/png", nil
	default:
		return "", ErrUnsupportedMediaType
	}
}

// DetectAndValidateImage kiem tra magic bytes va gioi han dung luong cua byte anh that.
func DetectAndValidateImage(data []byte) (mime string, ext string, err error) {
	if len(data) == 0 {
		return "", "", ErrEmptyMedia
	}
	if int64(len(data)) > MaxEventImageBytes {
		return "", "", ErrMediaTooLarge
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg", "jpg", nil
	}
	pngSig := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	if len(data) >= len(pngSig) && bytes.Equal(data[:len(pngSig)], pngSig) {
		return "image/png", "png", nil
	}
	return "", "", fmt.Errorf("%w", ErrUnsupportedMediaType)
}
