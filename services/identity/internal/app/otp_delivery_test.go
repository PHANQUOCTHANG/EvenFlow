package app_test

import (
	"context"
	"errors"
	"strings"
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

func TestRequestOTP_SMSGuiThanhCongVaChuanHoaSo(t *testing.T) {
	ctx := context.Background()

	t.Run("dang ky", func(t *testing.T) {
		rc := newFakeRedis()
		smsN := &signalNotifier{called: make(chan string, 1)}
		emailN := &signalNotifier{called: make(chan string, 1)}
		devCalled := false
		uc := app.NewRegisterUseCase(newFakeRepo(), &fakePasswordHasher{}, rc, emailN,
			app.WithSMSNotifier(smsN),
			app.WithDevOTPSink(func(_, _ string) { devCalled = true }),
		)

		if err := uc.RequestOTP(ctx, app.RequestOTPInput{Identifier: "0987654321"}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := waitCalled(t, smsN)
		want := "84987654321|" + rc.otpStore["0987654321"]
		if got != want {
			t.Fatalf("sms payload = %q, want %q", got, want)
		}
		if devCalled {
			t.Fatal("khong duoc goi devOTP khi da cau hinh SMS notifier")
		}
		select {
		case v := <-emailN.called:
			t.Fatalf("khong duoc goi email notifier cho SDT: %s", v)
		default:
		}
	})

	t.Run("quen mat khau", func(t *testing.T) {
		repo := newFakeRepo()
		rawPhone := "+84 987 654 321"
		repo.identities[rawPhone] = &domain.Identity{Phone: &rawPhone}
		rc := newFakeRedis()
		smsN := &signalNotifier{called: make(chan string, 1)}
		emailN := &signalNotifier{called: make(chan string, 1)}
		devCalled := false
		uc := app.NewForgotPasswordUseCase(repo, &fakePasswordHasher{}, rc, emailN,
			app.WithResetSMSNotifier(smsN),
			app.WithResetDevOTPSink(func(_, _ string) { devCalled = true }),
		)

		if err := uc.RequestResetOTP(ctx, rawPhone); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := waitCalled(t, smsN)
		want := "84987654321|" + rc.otpStore["reset_"+rawPhone]
		if got != want {
			t.Fatalf("sms payload = %q, want %q", got, want)
		}
		if devCalled {
			t.Fatal("khong duoc goi devOTP khi da cau hinh SMS notifier")
		}
		select {
		case v := <-emailN.called:
			t.Fatalf("khong duoc goi email notifier cho SDT: %s", v)
		default:
		}
	})
}

func TestRequestOTP_SMSLoiKhongLamHongRequest(t *testing.T) {
	ctx := context.Background()

	t.Run("dang ky", func(t *testing.T) {
		rc := newFakeRedis()
		smsN := &signalNotifier{called: make(chan string, 1), err: errors.New("sms gateway down")}
		uc := app.NewRegisterUseCase(newFakeRepo(), &fakePasswordHasher{}, rc, nil, app.WithSMSNotifier(smsN))

		if err := uc.RequestOTP(ctx, app.RequestOTPInput{Identifier: "0912345678"}); err != nil {
			t.Fatalf("SMS loi khong duoc lam request that bai: %v", err)
		}
		waitCalled(t, smsN)
		if len(rc.otpStore["0912345678"]) != 6 {
			t.Fatalf("OTP chua duoc luu dung: %q", rc.otpStore["0912345678"])
		}
	})

	t.Run("quen mat khau", func(t *testing.T) {
		repo := newFakeRepo()
		phone := "0912345678"
		repo.identities[phone] = &domain.Identity{Phone: &phone}
		rc := newFakeRedis()
		smsN := &signalNotifier{called: make(chan string, 1), err: errors.New("sms gateway down")}
		uc := app.NewForgotPasswordUseCase(repo, &fakePasswordHasher{}, rc, nil, app.WithResetSMSNotifier(smsN))

		if err := uc.RequestResetOTP(ctx, phone); err != nil {
			t.Fatalf("SMS loi khong duoc lam request that bai: %v", err)
		}
		waitCalled(t, smsN)
		if len(rc.otpStore["reset_"+phone]) != 6 {
			t.Fatalf("OTP reset chua duoc luu dung: %q", rc.otpStore["reset_"+phone])
		}
	})
}

func TestRequestOTP_SMSLogCheSoVaKhongLoOTP(t *testing.T) {
	logs := captureLogs(t)
	rc := newFakeRedis()
	smsN := &signalNotifier{called: make(chan string, 1), err: errors.New("sms timeout")}
	uc := app.NewRegisterUseCase(newFakeRepo(), &fakePasswordHasher{}, rc, nil, app.WithSMSNotifier(smsN))

	if err := uc.RequestOTP(context.Background(), app.RequestOTPInput{Identifier: "0912345678"}); err != nil {
		t.Fatal(err)
	}
	waitCalled(t, smsN)
	deadline := time.Now().Add(2 * time.Second)
	var out string
	for {
		out = logs.String()
		if strings.Contains(out, "khong gui duoc SMS OTP") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("het thoi gian cho log loi gui SMS OTP: %s", out)
		}
		time.Sleep(5 * time.Millisecond)
	}
	otp := rc.otpStore["0912345678"]
	for _, forbidden := range []string{"0912345678", "84912345678", otp} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("log lo gia tri nhay cam %q: %s", forbidden, out)
		}
	}
	if !strings.Contains(out, "8********78") {
		t.Fatalf("log phai chua so da che: %s", out)
	}
}

func TestRequestOTP_EmailKhongGoiSMSNotifier(t *testing.T) {
	ctx := context.Background()
	rc := newFakeRedis()
	emailN := &signalNotifier{called: make(chan string, 1)}
	smsN := &signalNotifier{called: make(chan string, 1)}
	uc := app.NewRegisterUseCase(newFakeRepo(), &fakePasswordHasher{}, rc, emailN, app.WithSMSNotifier(smsN))

	if err := uc.RequestOTP(ctx, app.RequestOTPInput{Identifier: "buyer@example.com"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := waitCalled(t, emailN)
	if !strings.HasPrefix(got, "buyer@example.com|") {
		t.Fatalf("email notifier payload = %q", got)
	}
	select {
	case v := <-smsN.called:
		t.Fatalf("khong duoc goi sms notifier cho email: %s", v)
	default:
	}
}
