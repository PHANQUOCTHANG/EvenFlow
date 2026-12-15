// Package domain chua logic nghiep vu thuan tuy cua antibot (0 phu thuoc ha tang).
package domain

import (
	"net/netip"
	"strconv"
	"strings"
)

// EvaluationInput la du lieu dau vao cho mot lan cham diem anti-bot.
type EvaluationInput struct {
	EventID        string
	IdentityID     string
	IP             string
	UserAgent      string
	DeviceFP       string
	TurnstileToken string
	Signals        Signals
	NowMs          int64
}

// Signals chua cac tin hieu hanh vi va thiet bi thu thap tu client.
type Signals struct {
	RenderToClickMs    int64
	HasInteraction     bool
	MouseMoves         int
	KeyPresses         int
	ScrollEvents       int
	HasWebGL           *bool
	TimezoneOffsetMin  *int
	ExpectedTZOffset   *int
	FontCount          *int
	WebDriver          bool
	SeatSequenceHash   string
	CardHash           string
}

// BehaviorState la trang thai tich luy trong cua so thoi gian (do Redis cung cap).
type BehaviorState struct {
	RequestTimestampsMs []int64
	DeviceIdentityCount int
	SubnetIdentityCount int
	CardIdentityCount   int
	SeatRepeatCount     int
	Unblocked           bool
}

// ParseSignals trich xuat tin hieu tu map JSON tho do client gui qua waitingroom.
func ParseSignals(raw map[string]any) Signals {
	if len(raw) == 0 {
		return Signals{}
	}
	var s Signals
	if v, ok := asInt64(raw["render_to_click_ms"]); ok {
		s.RenderToClickMs = v
	}
	if v, ok := asInt64(raw["mouse_moves"]); ok {
		s.HasInteraction = true
		s.MouseMoves = int(v)
	}
	if v, ok := asInt64(raw["key_presses"]); ok {
		s.HasInteraction = true
		s.KeyPresses = int(v)
	}
	if v, ok := asInt64(raw["scroll_events"]); ok {
		s.HasInteraction = true
		s.ScrollEvents = int(v)
	}
	if v, ok := raw["has_webgl"].(bool); ok {
		s.HasWebGL = &v
	}
	if v, ok := raw["webdriver"].(bool); ok {
		s.WebDriver = v
	}
	if v, ok := asInt64(raw["timezone_offset_min"]); ok {
		iv := int(v)
		s.TimezoneOffsetMin = &iv
	}
	if v, ok := asInt64(raw["expected_tz_offset"]); ok {
		iv := int(v)
		s.ExpectedTZOffset = &iv
	}
	if v, ok := asInt64(raw["font_count"]); ok {
		iv := int(v)
		s.FontCount = &iv
	}
	if v, ok := raw["seat_sequence_hash"].(string); ok {
		s.SeatSequenceHash = strings.TrimSpace(v)
	}
	if v, ok := raw["card_hash"].(string); ok {
		s.CardHash = strings.TrimSpace(v)
	}
	return s
}

// Subnet24 rut gon IPv4 ve dai /24 (hoac IPv6 /48) de dem cum IP cho rule R4.
func Subnet24(rawIP string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
	if err != nil {
		return ""
	}
	if addr.Is4() {
		p := netip.PrefixFrom(addr, 24).Masked()
		return p.String()
	}
	p := netip.PrefixFrom(addr, 48).Masked()
	return p.String()
}

func asInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case int64:
		return x, true
	case int:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}
