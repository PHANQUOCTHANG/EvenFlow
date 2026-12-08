package media

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
)

// CDNObjectStorage luu object trong bo nho (cho dev/test) va sinh URL CDN + presigned PUT URL (EVF-26).
type CDNObjectStorage struct {
	mu         sync.RWMutex
	objects    map[string]storedObject
	cdnBase    string
	uploadBase string
	signKey    []byte
}

type storedObject struct {
	contentType string
	data        []byte
}

func NewCDNObjectStorage(cdnBase, uploadBase string, signKey []byte) *CDNObjectStorage {
	if cdnBase == "" {
		cdnBase = "https://cdn.eventflow.local"
	}
	if uploadBase == "" {
		uploadBase = "https://storage.eventflow.local"
	}
	if len(signKey) == 0 {
		signKey = []byte("eventflow-media-dev-signing-key")
	}
	return &CDNObjectStorage{
		objects:    make(map[string]storedObject),
		cdnBase:    strings.TrimRight(cdnBase, "/"),
		uploadBase: strings.TrimRight(uploadBase, "/"),
		signKey:    signKey,
	}
}

func (s *CDNObjectStorage) PutObject(_ context.Context, key, contentType string, data []byte) (string, error) {
	cleanKey := strings.TrimLeft(key, "/")
	copied := make([]byte, len(data))
	copy(copied, data)

	s.mu.Lock()
	s.objects[cleanKey] = storedObject{contentType: contentType, data: copied}
	s.mu.Unlock()

	return s.cdnBase + "/" + cleanKey, nil
}

func (s *CDNObjectStorage) GetObject(key string) ([]byte, string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	obj, ok := s.objects[strings.TrimLeft(key, "/")]
	if !ok {
		return nil, "", false
	}
	return obj.data, obj.contentType, true
}

func (s *CDNObjectStorage) PresignUpload(_ context.Context, key, contentType string, maxBytes int64) (domain.PresignedUpload, error) {
	cleanKey := strings.TrimLeft(key, "/")
	exp := time.Now().UTC().Add(15 * time.Minute)
	canonical := fmt.Sprintf("PUT\n%s\n%s\n%d\n%d", cleanKey, contentType, maxBytes, exp.Unix())

	mac := hmac.New(sha256.New, s.signKey)
	_, _ = mac.Write([]byte(canonical))
	sig := hex.EncodeToString(mac.Sum(nil))

	q := url.Values{}
	q.Set("expires", fmt.Sprintf("%d", exp.Unix()))
	q.Set("max-bytes", fmt.Sprintf("%d", maxBytes))
	q.Set("content-type", contentType)
	q.Set("signature", sig)

	return domain.PresignedUpload{
		ObjectKey: cleanKey,
		Method:    "PUT",
		UploadURL: fmt.Sprintf("%s/%s?%s", s.uploadBase, cleanKey, q.Encode()),
		CDNURL:    s.cdnBase + "/" + cleanKey,
		ExpiresAt: exp,
	}, nil
}
