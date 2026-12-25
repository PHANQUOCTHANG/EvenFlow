package domain

import "time"

// Mode quyet dinh cach ap dung hanh dong anti-bot.
type Mode string

const (
	ModeEnforce Mode = "enforce"
	ModeShadow  Mode = "shadow"
	ModeOff     Mode = "off"
)

// Action la 4 tang xu ly cua anti-bot (khop constraint CHECK trong bang bot_decisions).
type Action string

const (
	ActionAllow     Action = "ALLOW"
	ActionChallenge Action = "CHALLENGE"
	ActionSlowLane  Action = "SLOW_LANE"
	ActionBlock     Action = "BLOCK"
)

// Decision la ban ghi quyet dinh co the giai thich va luu xuong Postgres (BR-B1).
type Decision struct {
	ID         int64     `json:"id,omitempty"`
	EventID    string    `json:"event_id"`
	IdentityID string    `json:"identity_id"`
	DeviceFP   string    `json:"device_fp,omitempty"`
	IP         string    `json:"ip,omitempty"`
	Score      float64   `json:"score"`
	Action     Action    `json:"action"`
	FiredRules []string  `json:"fired_rules"`
	CreatedAt  time.Time `json:"created_at"`
}

// Classify anh xa diem rui ro -> hanh dong theo 4 tang, co xet xac minh Turnstile va Mode.
func Classify(score float64, turnstileVerified bool, th Thresholds, mode Mode) (raw Action, effective Action) {
	switch {
	case score > th.BlockScoreMin:
		raw = ActionBlock
	case score >= th.SlowLaneScoreMin:
		raw = ActionSlowLane
	case score >= th.ChallengeScoreMin:
		if turnstileVerified {
			raw = ActionAllow
		} else {
			raw = ActionChallenge
		}
	default:
		raw = ActionAllow
	}

	switch mode {
	case ModeOff:
		return raw, ActionAllow
	case ModeShadow:
		if raw == ActionBlock || raw == ActionChallenge {
			return raw, ActionSlowLane
		}
		return raw, raw
	default:
		return raw, raw
	}
}
