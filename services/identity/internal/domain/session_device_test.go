package domain_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/eventflow/eventflow/services/identity/internal/domain"
	"github.com/google/uuid"
)

func TestNewRefreshTokenValue_NgauNhienVaHashKhop(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		raw, hash, err := domain.NewRefreshTokenValue()
		if err != nil {
			t.Fatal(err)
		}
		// 32 byte base64url khong padding = 43 ky tu (256 bit).
		if len(raw) != 43 {
			t.Fatalf("raw dai %d, muon 43 (256 bit)", len(raw))
		}
		if hash != domain.HashRefreshToken(raw) {
			t.Fatal("hash tra ve khong khop HashRefreshToken(raw)")
		}
		if raw == hash {
			t.Fatal("khong duoc luu raw lam hash")
		}
		if seen[raw] {
			t.Fatal("hai refresh token trung nhau")
		}
		seen[raw] = true
	}
}

func TestHashRefreshToken_SHA256Hex(t *testing.T) {
	sum := sha256.Sum256([]byte("abc"))
	want := hex.EncodeToString(sum[:])
	if got := domain.HashRefreshToken("abc"); got != want {
		t.Fatalf("hash = %s, muon %s", got, want)
	}
	if domain.HashRefreshToken("abc") == domain.HashRefreshToken("abd") {
		t.Fatal("token khac nhau phai cho hash khac nhau")
	}
}

func TestDeviceContext_KhuHoiDuocVaPhanBietThieu(t *testing.T) {
	if _, ok := domain.DeviceFromContext(context.Background()); ok {
		t.Fatal("ctx tran khong duoc co device")
	}
	id := uuid.New()
	got, ok := domain.DeviceFromContext(domain.ContextWithDevice(context.Background(), id))
	if !ok || got != id {
		t.Fatalf("got (%v, %v), muon (%v, true)", got, ok, id)
	}
}
