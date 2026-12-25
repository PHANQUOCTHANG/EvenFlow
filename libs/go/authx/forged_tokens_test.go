package authx

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

// Token co chu ky DUNG nhung noi dung hong: nguoi nao biet secret (hoac loi ky o noi khac)
// co the tao ra, nen Verify van phai tu choi dung loai loi thay vi tin payload.

var forgeSecret = []byte("forge-secret-for-tests-32-bytes!")

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func qrSigned(payload string) string {
	m := hmac.New(sha256.New, forgeSecret)
	m.Write([]byte(payload))
	return payload + "." + b64(m.Sum(nil))
}

func queueSigned(payload string) string {
	return queueTokenPrefix + payload + "." + b64(queueMAC(forgeSecret, payload))
}

func TestQRVerify_ChuKyDungNhungPayloadHong(t *testing.T) {
	e, err := NewQREngine(forgeSecret)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		payload string
		want    error
	}{
		{"payload khong phai base64", "!!!not-base64!!!", ErrTamperedQR},
		{"payload khong phai JSON", b64([]byte("khong phai json")), ErrTamperedQR},
		{"thieu tid/oid/eid/jti", b64([]byte(`{"tid":"t1","oid":"o1"}`)), ErrMissingClaims},
	}
	for _, c := range cases {
		if _, err := e.Verify(qrSigned(c.payload)); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, mong %v", c.name, err, c.want)
		}
	}
}

func TestQRVerify_QuaHanDungDongHoGia(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	e, _ := NewQREngine(forgeSecret)
	e.WithClock(func() time.Time { return now })
	e.WithClock(nil) // nil phai duoc bo qua, giu dong ho cu

	claims := TicketClaims{TicketID: "t", OrderID: "o", EventID: "e", JTI: "j", ExpiresAt: now.Unix() - 1}
	qr, _, err := e.Sign(claims)
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Verify(qr)
	if !errors.Is(err, ErrExpiredQR) {
		t.Fatalf("err = %v, mong ErrExpiredQR", err)
	}
	if got.TicketID != "t" {
		t.Errorf("khi het han van tra claims de noi goi ghi log, nhan %+v", got)
	}
	if claims.IssuedAt != 0 {
		t.Error("Sign khong duoc sua claims cua nguoi goi")
	}
}

func TestVerifyQueueToken_ChuKyDungNhungPayloadHong(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cases := map[string]string{
		"payload khong phai base64": "!!!",
		"payload khong phai JSON":   b64([]byte("khong phai json")),
		"thieu eid/sub/jti":         b64([]byte(`{"iat":1,"exp":1900000000}`)),
		"thieu exp":                 b64([]byte(`{"eid":"e","sub":"s","jti":"j","iat":1}`)),
	}
	for name, payload := range cases {
		if _, err := VerifyQueueToken(forgeSecret, queueSigned(payload), now); !errors.Is(err, ErrInvalidQueueToken) {
			t.Errorf("%s: err = %v, mong ErrInvalidQueueToken", name, err)
		}
	}
}

func TestVerifyQueueToken_SecretNganBiTuChoi(t *testing.T) {
	if _, err := VerifyQueueToken([]byte("short"), "q1.a.b", time.Now()); !errors.Is(err, ErrInvalidSecret) {
		t.Errorf("err = %v, mong ErrInvalidSecret", err)
	}
}

func TestVerifyQueueToken_HetHanTaiDungThoiDiemHetHan(t *testing.T) {
	iat := time.Unix(1_800_000_000, 0)
	tok, err := SignQueueToken(forgeSecret, QueueClaims{
		EventID: "e", Subject: "s", JTI: "j", IssuedAt: iat, ExpiresAt: iat.Add(time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyQueueToken(forgeSecret, tok, iat.Add(time.Minute-time.Second)); err != nil {
		t.Errorf("truoc han phai hop le: %v", err)
	}
	if _, err := VerifyQueueToken(forgeSecret, tok, iat.Add(time.Minute)); !errors.Is(err, ErrExpiredQueueToken) {
		t.Errorf("dung luc het han phai bi tu choi, nhan %v", err)
	}
}
