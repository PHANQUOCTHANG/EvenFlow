package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/authx"
	"github.com/eventflow/eventflow/services/identity/internal/app"
	"github.com/eventflow/eventflow/services/identity/internal/domain"
	"github.com/google/uuid"
)

// failingRefreshRepo boc memRefreshRepo de ep loi o tung buoc (Create / SetDevice / Revoke).
type failingRefreshRepo struct {
	*memRefreshRepo
	createErr, setDeviceErr, revokeErr error
}

func (f *failingRefreshRepo) Create(ctx context.Context, t *domain.RefreshToken) error {
	if f.createErr != nil {
		return f.createErr
	}
	return f.memRefreshRepo.Create(ctx, t)
}

func (f *failingRefreshRepo) SetDevice(ctx context.Context, tokenID, deviceID uuid.UUID) error {
	if f.setDeviceErr != nil {
		return f.setDeviceErr
	}
	return f.memRefreshRepo.SetDevice(ctx, tokenID, deviceID)
}

func (f *failingRefreshRepo) RevokeFamilyByHash(ctx context.Context, hash, reason string, now time.Time) error {
	if f.revokeErr != nil {
		return f.revokeErr
	}
	return f.memRefreshRepo.RevokeFamilyByHash(ctx, hash, reason, now)
}

// stubDevices thay DeviceRegistrar: tra ve id co dinh hoac loi.
type stubDevices struct {
	id  uuid.UUID
	err error
	got *domain.DeviceInfo
}

func (d *stubDevices) Register(_ context.Context, _ uuid.UUID, info domain.DeviceInfo) (uuid.UUID, error) {
	d.got = &info
	return d.id, d.err
}

type failingRevoker struct{ err error }

func (r failingRevoker) RevokeAllForIdentity(context.Context, uuid.UUID, string, time.Time) error {
	return r.err
}

func newFailingSession(t *testing.T) (*sessionFixture, *failingRefreshRepo) {
	t.Helper()
	f := newSessionFixture(t)
	fr := &failingRefreshRepo{memRefreshRepo: f.repo}
	f.svc = app.NewSessionService(sessionSecret, f.ids, fr, f.audit).
		WithClock(func() time.Time { return f.now })
	return f, fr
}

func TestSession_GenerateTokens_LoiLuuRefreshTokenKhongTraToken(t *testing.T) {
	f, fr := newFailingSession(t)
	fr.createErr = errors.New("db down")

	pair, err := f.svc.GenerateTokens(context.Background(), f.identity)
	if err == nil || !errors.Is(err, fr.createErr) {
		t.Fatalf("muon loi boc db down, nhan %v", err)
	}
	if pair != nil {
		t.Fatal("khong duoc tra token khi chua luu duoc refresh token")
	}
}

func TestSession_BiMatKhongDuDaiThiKhongKyDuocAccessToken(t *testing.T) {
	f := newSessionFixture(t)
	short := app.NewSessionService([]byte("short"), f.ids, f.repo, f.audit).
		WithClock(func() time.Time { return f.now })

	pair, err := short.GenerateTokens(context.Background(), f.identity)
	if !errors.Is(err, authx.ErrInvalidSecret) {
		t.Fatalf("muon ErrInvalidSecret, nhan %v", err)
	}
	if pair != nil {
		t.Fatal("khong duoc tra token khi ky that bai")
	}
}

func TestSession_GenerateTokens_GanDeviceTuContext(t *testing.T) {
	f := newSessionFixture(t)
	did := uuid.New()
	ctx := domain.ContextWithDevice(context.Background(), did)

	pair, err := f.svc.GenerateTokens(ctx, f.identity)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := authx.VerifyAccessToken(sessionSecret, pair.AccessToken, f.now)
	if err != nil {
		t.Fatal(err)
	}
	if claims.DeviceID != did.String() {
		t.Fatalf("device trong token = %q, muon %q", claims.DeviceID, did)
	}
}

func TestSession_Refresh_DeviceMoi(t *testing.T) {
	ctx := context.Background()
	info := domain.DeviceInfo{Fingerprint: "fingerprint-0001", IP: "10.0.0.1"}

	t.Run("khong cau hinh dang ky thiet bi thi tu choi", func(t *testing.T) {
		f := newSessionFixture(t)
		pair, _ := f.svc.GenerateTokens(ctx, f.identity)
		if _, _, err := f.svc.Refresh(ctx, pair.RefreshToken, &info); err == nil {
			t.Fatal("gui device ma service khong co registrar phai bao loi")
		}
	})

	t.Run("dang ky loi thi tra loi", func(t *testing.T) {
		f := newSessionFixture(t)
		pair, _ := f.svc.GenerateTokens(ctx, f.identity)
		boom := errors.New("qua so thiet bi")
		f.svc.WithDevices(&stubDevices{err: boom})
		if _, _, err := f.svc.Refresh(ctx, pair.RefreshToken, &info); !errors.Is(err, boom) {
			t.Fatalf("muon %v, nhan %v", boom, err)
		}
	})

	t.Run("gan thiet bi moi vao phien va vao access token", func(t *testing.T) {
		f := newSessionFixture(t)
		pair, _ := f.svc.GenerateTokens(ctx, f.identity)
		dev := &stubDevices{id: uuid.New()}
		f.svc.WithDevices(dev)

		next, ident, err := f.svc.Refresh(ctx, pair.RefreshToken, &info)
		if err != nil {
			t.Fatal(err)
		}
		if dev.got == nil || dev.got.Fingerprint != info.Fingerprint {
			t.Fatalf("registrar khong nhan dung device: %+v", dev.got)
		}
		if ident.ID != f.identity.ID {
			t.Fatal("identity tra ve sai")
		}
		claims, _ := authx.VerifyAccessToken(sessionSecret, next.AccessToken, f.now)
		if claims.DeviceID != dev.id.String() {
			t.Fatalf("device trong token = %q, muon %q", claims.DeviceID, dev.id)
		}
		// Hang refresh moi phai mang device, de lan refresh sau khong can gui lai.
		row := f.repo.rows[domain.HashRefreshToken(next.RefreshToken)]
		if row == nil || row.DeviceID == nil || *row.DeviceID != dev.id {
			t.Fatalf("refresh token moi chua gan device: %+v", row)
		}
	})

	t.Run("cung thiet bi cu thi khong ghi lai SetDevice", func(t *testing.T) {
		f, fr := newFailingSession(t)
		did := uuid.New()
		pair, _ := f.svc.GenerateTokens(domain.ContextWithDevice(ctx, did), f.identity)
		fr.setDeviceErr = errors.New("khong duoc goi")
		f.svc.WithDevices(&stubDevices{id: did})

		if _, _, err := f.svc.Refresh(ctx, pair.RefreshToken, &info); err != nil {
			t.Fatalf("thiet bi khong doi thi khong duoc dung SetDevice: %v", err)
		}
	})

	t.Run("loi SetDevice duoc boc lai", func(t *testing.T) {
		f, fr := newFailingSession(t)
		pair, _ := f.svc.GenerateTokens(ctx, f.identity)
		fr.setDeviceErr = errors.New("update that bai")
		f.svc.WithDevices(&stubDevices{id: uuid.New()})

		_, _, err := f.svc.Refresh(ctx, pair.RefreshToken, &info)
		if !errors.Is(err, fr.setDeviceErr) {
			t.Fatalf("muon loi boc update that bai, nhan %v", err)
		}
	})
}

func TestSession_Refresh_LoiHaTang(t *testing.T) {
	ctx := context.Background()

	t.Run("token rong bi tu choi", func(t *testing.T) {
		f := newSessionFixture(t)
		if _, _, err := f.svc.Refresh(ctx, "", nil); !errors.Is(err, domain.ErrRefreshTokenInvalid) {
			t.Fatalf("nhan %v", err)
		}
	})

	t.Run("loi doc identity khac NotFound duoc giu nguyen", func(t *testing.T) {
		f := newSessionFixture(t)
		pair, _ := f.svc.GenerateTokens(ctx, f.identity)
		f.ids.findErr = errors.New("db timeout")
		_, _, err := f.svc.Refresh(ctx, pair.RefreshToken, nil)
		if err == nil || errors.Is(err, domain.ErrRefreshTokenInvalid) || err.Error() != "db timeout" {
			t.Fatalf("muon loi db timeout, nhan %v", err)
		}
	})

	t.Run("khong co audit repo van thu hoi khi bi dung lai", func(t *testing.T) {
		f := newSessionFixture(t)
		svc := app.NewSessionService(sessionSecret, f.ids, f.repo, nil).
			WithClock(func() time.Time { return f.now })
		pair, _ := svc.GenerateTokens(ctx, f.identity)
		if _, _, err := svc.Refresh(ctx, pair.RefreshToken, nil); err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.Refresh(ctx, pair.RefreshToken, nil); !errors.Is(err, domain.ErrRefreshTokenReused) {
			t.Fatalf("dung lai token cu phai la ErrRefreshTokenReused, nhan %v", err)
		}
	})

	t.Run("bi mat qua ngan thi Refresh khong ky duoc access token", func(t *testing.T) {
		f := newSessionFixture(t)
		pair, _ := f.svc.GenerateTokens(ctx, f.identity)
		short := app.NewSessionService([]byte("short"), f.ids, f.repo, f.audit).
			WithClock(func() time.Time { return f.now })
		if _, _, err := short.Refresh(ctx, pair.RefreshToken, nil); !errors.Is(err, authx.ErrInvalidSecret) {
			t.Fatalf("nhan %v", err)
		}
	})
}

func TestSession_Logout_Idempotent(t *testing.T) {
	ctx := context.Background()

	t.Run("token rong khong phai la loi", func(t *testing.T) {
		f := newSessionFixture(t)
		if err := f.svc.Logout(ctx, ""); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("loi repo duoc tra ve", func(t *testing.T) {
		f, fr := newFailingSession(t)
		fr.revokeErr = errors.New("db down")
		if err := f.svc.Logout(ctx, "bat-ky-token"); !errors.Is(err, fr.revokeErr) {
			t.Fatalf("nhan %v", err)
		}
	})
}

func TestForgotPassword_ResetPassword_LoiThuHoiPhienDuocBao(t *testing.T) {
	f := newSessionFixture(t)
	redisClient := newFakeRedis()
	redisClient.otpStore["reset_buyer@example.com"] = "123456"
	boom := errors.New("redis revoke fail")
	uc := app.NewForgotPasswordUseCase(f.ids, &fakePasswordHasher{}, redisClient, nil, app.WithSessionRevoker(failingRevoker{boom}))

	err := uc.ResetPassword(context.Background(), app.ResetPasswordInput{
		Identifier: "buyer@example.com", OTP: "123456", NewPassword: "mat-khau-moi-123",
	})
	if !errors.Is(err, boom) {
		t.Fatalf("loi thu hoi phien phai duoc bao, nhan %v", err)
	}
	if f.identity.PasswordHash != "hashed:mat-khau-moi-123" {
		t.Fatalf("mat khau da doi truoc khi thu hoi phien, hash = %q", f.identity.PasswordHash)
	}
}
