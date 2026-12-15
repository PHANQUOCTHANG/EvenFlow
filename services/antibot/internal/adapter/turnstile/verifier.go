package turnstile

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Verifier xac minh token Turnstile voi Cloudflare hoac che do mock local.
type Verifier struct {
	secret string
	mock   bool
	url    string
	client *http.Client
}

func NewVerifier(secret string, mock bool, verifyURL string, timeout time.Duration) *Verifier {
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	return &Verifier{
		secret: secret,
		mock:   mock,
		url:    verifyURL,
		client: &http.Client{Timeout: timeout},
	}
}

func (v *Verifier) Verify(ctx context.Context, token, remoteIP string) (bool, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return false, nil
	}
	if v.mock || v.secret == "" {
		return token != "invalid-turnstile", nil
	}

	form := url.Values{}
	form.Set("secret", v.secret)
	form.Set("response", token)
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.url, strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := v.client.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()

	var body struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return false, err
	}
	return body.Success, nil
}
