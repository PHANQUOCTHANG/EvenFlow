package turnstile

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestVerify_EmptyOrBlankTokenAlwaysFalse(t *testing.T) {
	v := NewVerifier("", true, "", 0)
	for _, tok := range []string{"", "   "} {
		if ok, err := v.Verify(context.Background(), tok, "1.1.1.1"); ok || err != nil {
			t.Fatalf("token %q: ok=%v err=%v", tok, ok, err)
		}
	}
}

func TestVerify_MockModeAcceptsAllButInvalidMarker(t *testing.T) {
	for _, v := range []*Verifier{NewVerifier("secret", true, "http://unused.invalid", 0), NewVerifier("", false, "http://unused.invalid", 0)} {
		if ok, err := v.Verify(context.Background(), "good-token", ""); !ok || err != nil {
			t.Fatalf("good token: ok=%v err=%v", ok, err)
		}
		if ok, err := v.Verify(context.Background(), " invalid-turnstile ", ""); ok || err != nil {
			t.Fatalf("invalid marker must fail: ok=%v err=%v", ok, err)
		}
	}
}

func TestVerify_RealModePostsFormAndReadsSuccess(t *testing.T) {
	var gotForm url.Values
	var gotCT, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotForm, gotCT, gotMethod = r.PostForm, r.Header.Get("Content-Type"), r.Method
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	v := NewVerifier("s3cret", false, srv.URL, time.Second)
	ok, err := v.Verify(context.Background(), " tok-1 ", "9.9.9.9")
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if gotMethod != http.MethodPost || gotCT != "application/x-www-form-urlencoded" {
		t.Fatalf("method=%s ct=%s", gotMethod, gotCT)
	}
	if gotForm.Get("secret") != "s3cret" || gotForm.Get("response") != "tok-1" || gotForm.Get("remoteip") != "9.9.9.9" {
		t.Fatalf("form %v", gotForm)
	}

	// remoteip la tuy chon: bo qua khi rong.
	if _, err := v.Verify(context.Background(), "tok-2", ""); err != nil {
		t.Fatal(err)
	}
	if _, has := gotForm["remoteip"]; has {
		t.Fatalf("remoteip must be omitted when empty: %v", gotForm)
	}
}

func TestVerify_RealModeRejectedByCloudflare(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
	}))
	defer srv.Close()
	ok, err := NewVerifier("s", false, srv.URL, time.Second).Verify(context.Background(), "t", "")
	if ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestVerify_RealModeErrors(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html>not json</html>`))
	}))
	defer bad.Close()
	if ok, err := NewVerifier("s", false, bad.URL, time.Second).Verify(context.Background(), "t", ""); ok || err == nil {
		t.Fatalf("garbled body must be an error (fail closed): ok=%v err=%v", ok, err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer slow.Close()
	if ok, err := NewVerifier("s", false, slow.URL, 50*time.Millisecond).Verify(context.Background(), "t", ""); ok || err == nil {
		t.Fatalf("timeout must fail closed: ok=%v err=%v", ok, err)
	}

	if ok, err := NewVerifier("s", false, "http://[::1", time.Second).Verify(context.Background(), "t", ""); ok || err == nil {
		t.Fatalf("bad url must error: ok=%v err=%v", ok, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ok, err := NewVerifier("s", false, bad.URL, time.Second).Verify(ctx, "t", ""); ok || err == nil {
		t.Fatalf("cancelled ctx must error: ok=%v err=%v", ok, err)
	}
}
