package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/identity/internal/app"
	"github.com/eventflow/eventflow/services/identity/internal/domain"
)

// signalNotifier bao ve kenh khi SendOTP duoc goi (chay trong goroutine) roi tra loi.
type signalNotifier struct {
	called chan string
	err    error
}

func (n *signalNotifier) SendOTP(_ context.Context, to, otp string) error {
	n.called <- to + "|" + otp
	return n.err
}

func waitCalled(t *testing.T, n *signalNotifier) string {
	t.Helper()
	select {
	case v := <-n.called:
		// Cho goroutine ghi log loi xong de khong ro ri sang test sau.
		time.Sleep(20 * time.Millisecond)
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("notifier khong duoc goi")
		return ""
	}
}

// Gui email OTP la best-effort: SMTP loi khong duoc lam hong request, OTP van nam trong Redis
// de nguoi dung bam "gui lai" hoac nhan qua kenh khac.
func TestRequestOTP_EmailLoiKhongLamHongRequest(t *testing.T) {
	ctx := context.Background()

	t.Run("dang ky", func(t *testing.T) {
		rc := newFakeRedis()
		n := &signalNotifier{called: make(chan string, 1), err: errors.New("smtp down")}
		uc := app.NewRegisterUseCase(newFakeRepo(), &fakePasswordHasher{}, rc, n)

		if err := uc.RequestOTP(ctx, app.RequestOTPInput{Identifier: "new@example.com"}); err != nil {
			t.Fatalf("SMTP loi khong duoc lam request that bai: %v", err)
		}
		waitCalled(t, n)
		if len(rc.otpStore["new@example.com"]) != 6 {
			t.Fatalf("OTP chua duoc luu dung: %q", rc.otpStore["new@example.com"])
		}
	})

	t.Run("quen mat khau", func(t *testing.T) {
		repo := newFakeRepo()
		email := "old@example.com"
		repo.identities[email] = &domain.Identity{Email: &email}
		rc := newFakeRedis()
		n := &signalNotifier{called: make(chan string, 1), err: errors.New("smtp down")}
		uc := app.NewForgotPasswordUseCase(repo, &fakePasswordHasher{}, rc, n)

		if err := uc.RequestResetOTP(ctx, email); err != nil {
			t.Fatalf("SMTP loi khong duoc lam request that bai: %v", err)
		}
		waitCalled(t, n)
		if len(rc.otpStore["reset_"+email]) != 6 {
			t.Fatalf("OTP reset chua duoc luu dung: %q", rc.otpStore["reset_"+email])
		}
	})
}

func TestVerifyOTP_SoDienThoaiKhongChuanHoaDuocBiTuChoi(t *testing.T) {
	rc := newFakeRedis()
	rc.otpStore["12345"] = "654321" // OTP khop nhung identifier khong phai SDT VN hop le
	repo := newFakeRepo()
	uc := app.NewRegisterUseCase(repo, &fakePasswordHasher{}, rc, nil)

	_, err := uc.VerifyOTP(context.Background(), app.VerifyOTPInput{
		Identifier: "12345", OTP: "654321", Password: "mat-khau-du-dai",
	})
	if !errors.Is(err, app.ErrInvalidIdentifier) {
		t.Fatalf("muon ErrInvalidIdentifier, nhan %v", err)
	}
	if len(repo.identities) != 0 {
		t.Fatal("khong duoc luu identity khi identifier khong hop le")
	}
}
