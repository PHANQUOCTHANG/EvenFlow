package domain

import "testing"

func TestEvaluateRules_AllSevenRulesAndClamping(t *testing.T) {
	noWebGL := false
	tzClient := 0
	tzExpected := -420
	fontCount := 2

	in := EvaluationInput{
		EventID:    "ev-1",
		IdentityID: "id-1",
		IP:         "203.0.113.10",
		UserAgent:  "HeadlessChrome/120.0",
		DeviceFP:   "fp-1",
		Signals: Signals{
			RenderToClickMs:   80,
			HasInteraction:    true,
			MouseMoves:        0,
			KeyPresses:        0,
			ScrollEvents:      0,
			HasWebGL:          &noWebGL,
			TimezoneOffsetMin: &tzClient,
			ExpectedTZOffset:  &tzExpected,
			FontCount:         &fontCount,
			WebDriver:         true,
		},
	}
	st := BehaviorState{
		RequestTimestampsMs: []int64{1000, 1500, 2000, 2500},
		DeviceIdentityCount: 8,
		SubnetIdentityCount: 2,
		CardIdentityCount:   4,
		SeatRepeatCount:     2,
	}

	score, hits := EvaluateRules(in, st, DefaultThresholds())
	if score != 1.0 {
		t.Fatalf("expected score clamped to 1.0, got %v", score)
	}
	if len(hits) != 7 {
		t.Fatalf("expected all 7 rules to fire, got %d (%+v)", len(hits), hits)
	}
}

func TestEvaluateRules_UnblockedBypasses(t *testing.T) {
	in := EvaluationInput{
		UserAgent: "curl/8.0",
		Signals:   Signals{RenderToClickMs: 10, HasInteraction: true},
	}
	score, hits := EvaluateRules(in, BehaviorState{Unblocked: true}, DefaultThresholds())
	if score != 0 || len(hits) != 0 {
		t.Fatalf("expected unblocked score=0 hits=0, got %v %v", score, hits)
	}
}

func TestClassify_FourTiersAndModes(t *testing.T) {
	th := DefaultThresholds()

	if raw, eff := Classify(0.10, false, th, ModeEnforce); raw != ActionAllow || eff != ActionAllow {
		t.Fatalf("expected ALLOW, got %s/%s", raw, eff)
	}
	if raw, eff := Classify(0.45, false, th, ModeEnforce); raw != ActionChallenge || eff != ActionChallenge {
		t.Fatalf("expected CHALLENGE, got %s/%s", raw, eff)
	}
	if raw, eff := Classify(0.45, true, th, ModeEnforce); raw != ActionAllow || eff != ActionAllow {
		t.Fatalf("expected verified CHALLENGE -> ALLOW, got %s/%s", raw, eff)
	}
	if raw, eff := Classify(0.70, false, th, ModeEnforce); raw != ActionSlowLane || eff != ActionSlowLane {
		t.Fatalf("expected SLOW_LANE, got %s/%s", raw, eff)
	}
	if raw, eff := Classify(0.90, false, th, ModeEnforce); raw != ActionBlock || eff != ActionBlock {
		t.Fatalf("expected BLOCK, got %s/%s", raw, eff)
	}
	if raw, eff := Classify(0.90, false, th, ModeShadow); raw != ActionBlock || eff != ActionSlowLane {
		t.Fatalf("expected shadow BLOCK -> SLOW_LANE, got %s/%s", raw, eff)
	}
	if raw, eff := Classify(0.90, false, th, ModeOff); raw != ActionBlock || eff != ActionAllow {
		t.Fatalf("expected off -> ALLOW, got %s/%s", raw, eff)
	}
}

func TestParseSignalsAndSubnet24(t *testing.T) {
	s := ParseSignals(map[string]any{
		"render_to_click_ms": float64(95),
		"mouse_moves":        0,
		"key_presses":        "2",
		"has_webgl":          true,
		"webdriver":          false,
		"seat_sequence_hash": "abc",
	})
	if s.RenderToClickMs != 95 || !s.HasInteraction || s.KeyPresses != 2 || s.SeatSequenceHash != "abc" {
		t.Fatalf("unexpected parsed signals: %+v", s)
	}
	if got := Subnet24("192.168.10.42"); got != "192.168.10.0/24" {
		t.Fatalf("expected 192.168.10.0/24, got %q", got)
	}
	if got := Subnet24("invalid"); got != "" {
		t.Fatalf("expected empty for invalid IP, got %q", got)
	}
}
