// Package antibotadapter connects ticketing to antibot-svc over internal HTTP with a short timeout.
package antibotadapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient constructs a fail-open HTTP client for antibot evaluation.
func NewClient(baseURL string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 20 * time.Millisecond
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: timeout},
	}
}

// Check evaluates client signals via antibot-svc. On any transport/HTTP/decode error it fails open
// (allow=true, challenge=false, err!=nil) so a degraded antibot never blocks legitimate buyers.
func (c *Client) Check(ctx context.Context, eventID, identityID string, signals map[string]any) (allow bool, challenge bool, err error) {
	payload := map[string]any{
		"event_id":    eventID,
		"identity_id": identityID,
		"signals":     signals,
	}
	if v, ok := signals["_ip"].(string); ok {
		payload["ip"] = v
	}
	if v, ok := signals["_ua"].(string); ok {
		payload["user_agent"] = v
	}
	if v, ok := signals["_device_fp"].(string); ok {
		payload["device_fp"] = v
	}
	if v, ok := signals["_turnstile_token"].(string); ok {
		payload["turnstile_token"] = v
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return true, false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/v1/antibot/evaluate", bytes.NewReader(raw))
	if err != nil {
		return true, false, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return true, false, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return true, false, fmt.Errorf("antibot HTTP %d", resp.StatusCode)
	}
	var out struct {
		Allow     bool `json:"allow"`
		Challenge bool `json:"challenge"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return true, false, err
	}
	return out.Allow, out.Challenge, nil
}
