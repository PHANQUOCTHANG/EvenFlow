package domain

import "testing"

func boolPtr(b bool) *bool { return &b }
func intPtr(i int) *int    { return &i }

func hitIDs(hits []RuleHit) map[RuleID]bool {
	m := map[RuleID]bool{}
	for _, h := range hits {
		m[h.ID] = true
	}
	return m
}

// R5: moi tin hieu headless doc lap phai kich hoat rule, nguoi dung binh thuong thi khong.
func TestEvaluateRules_R5HeadlessSignals(t *testing.T) {
	th := DefaultThresholds()
	cases := []struct {
		name string
		ua   string
		sig  Signals
		want bool
	}{
		{"clean browser", "Mozilla/5.0 Chrome/120", Signals{HasWebGL: boolPtr(true), FontCount: intPtr(40), TimezoneOffsetMin: intPtr(-420), ExpectedTZOffset: intPtr(-420)}, false},
		{"empty UA no signals", "", Signals{}, false},
		{"webdriver flag", "Mozilla/5.0", Signals{WebDriver: true}, true},
		{"no webgl", "Mozilla/5.0", Signals{HasWebGL: boolPtr(false)}, true},
		{"too few fonts", "Mozilla/5.0", Signals{FontCount: intPtr(3)}, true},
		{"zero fonts is unknown not headless", "Mozilla/5.0", Signals{FontCount: intPtr(0)}, false},
		{"exactly five fonts ok", "Mozilla/5.0", Signals{FontCount: intPtr(5)}, false},
		{"timezone mismatch", "Mozilla/5.0", Signals{TimezoneOffsetMin: intPtr(0), ExpectedTZOffset: intPtr(-420)}, true},
		{"timezone only client side", "Mozilla/5.0", Signals{TimezoneOffsetMin: intPtr(0)}, false},
		{"headless UA", "  HeadlessChrome/120 ", Signals{}, true},
		{"playwright UA", "Mozilla Playwright", Signals{}, true},
		{"puppeteer UA", "puppeteer", Signals{}, true},
		{"selenium UA", "Selenium/4", Signals{}, true},
		{"python UA", "python-requests/2.31", Signals{}, true},
		{"curl UA", "curl/8.0", Signals{}, true},
		{"go client UA", "Go-http-client/1.1", Signals{}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			score, hits := EvaluateRules(EvaluationInput{UserAgent: c.ua, Signals: c.sig}, BehaviorState{}, th)
			got := hitIDs(hits)[RuleR5HeadlessUA]
			if got != c.want {
				t.Fatalf("R5 fired=%v want %v (hits=%+v)", got, c.want, hits)
			}
			if c.want && score != 0.35 {
				t.Fatalf("expected score 0.35 from R5 alone, got %v", score)
			}
			if !c.want && score != 0 {
				t.Fatalf("expected score 0, got %v", score)
			}
		})
	}
}

// R1: nhip may chi kich hoat khi du mau, trung binh du nho va do lech chuan thap.
func TestEvaluateRules_R1MachineRhythm(t *testing.T) {
	th := DefaultThresholds()
	cases := []struct {
		name string
		ts   []int64
		want bool
	}{
		{"too few samples", []int64{0, 500, 1000}, false},
		{"perfect rhythm", []int64{0, 500, 1000, 1500, 2000}, true},
		{"jitter within 15ms", []int64{0, 500, 1010, 1500}, true},
		{"human jitter", []int64{0, 300, 1100, 1400, 3000}, false},
		{"mean above 2000ms is slow not bot", []int64{0, 3000, 6000, 9000}, false},
		{"negative deltas dropped leaving too few", []int64{1000, 500, 400, 300}, false},
		{"negative delta skipped but rest regular", []int64{0, 500, 1000, 1500, 100}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, hits := EvaluateRules(EvaluationInput{}, BehaviorState{RequestTimestampsMs: c.ts}, th)
			if got := hitIDs(hits)[RuleR1MachineRhythm]; got != c.want {
				t.Fatalf("R1 fired=%v want %v", got, c.want)
			}
		})
	}
}

// Moi luat don le phai cho dung diem trong so va chi dung luat do.
func TestEvaluateRules_SingleRuleWeightsAndBoundaries(t *testing.T) {
	th := DefaultThresholds()
	cases := []struct {
		name  string
		in    EvaluationInput
		st    BehaviorState
		rule  RuleID
		score float64
	}{
		{"R2 fast click", EvaluationInput{Signals: Signals{RenderToClickMs: 119}}, BehaviorState{}, RuleR2FastClick, 0.35},
		{"R3 interaction all zero", EvaluationInput{Signals: Signals{HasInteraction: true}}, BehaviorState{}, RuleR3NoInteraction, 0.25},
		{"R4 device", EvaluationInput{}, BehaviorState{DeviceIdentityCount: 6}, RuleR4ClusteredActor, 0.40},
		{"R4 subnet", EvaluationInput{}, BehaviorState{SubnetIdentityCount: 6}, RuleR4ClusteredActor, 0.40},
		{"R6 shared card", EvaluationInput{}, BehaviorState{CardIdentityCount: 4}, RuleR6SharedCard, 0.45},
		{"R7 repeated seat flow (>=)", EvaluationInput{}, BehaviorState{SeatRepeatCount: 2}, RuleR7RepeatedSeatFlow, 0.30},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			score, hits := EvaluateRules(c.in, c.st, th)
			if len(hits) != 1 || hits[0].ID != c.rule || hits[0].Reason == "" {
				t.Fatalf("expected only %s with a reason, got %+v", c.rule, hits)
			}
			if score != c.score {
				t.Fatalf("score=%v want %v", score, c.score)
			}
		})
	}

	// Duoi/bang nguong thi khong kich hoat (R2: > 0 && < 120; R4: > 5; R6: > 3; R7: >= 2).
	quiet := []struct {
		name string
		in   EvaluationInput
		st   BehaviorState
	}{
		{"R2 exactly 120ms", EvaluationInput{Signals: Signals{RenderToClickMs: 120}}, BehaviorState{}},
		{"R2 unknown 0ms", EvaluationInput{}, BehaviorState{}},
		{"R3 mouse moved", EvaluationInput{Signals: Signals{HasInteraction: true, MouseMoves: 1}}, BehaviorState{}},
		{"R3 keys pressed", EvaluationInput{Signals: Signals{HasInteraction: true, KeyPresses: 1}}, BehaviorState{}},
		{"R3 scrolled", EvaluationInput{Signals: Signals{HasInteraction: true, ScrollEvents: 1}}, BehaviorState{}},
		{"R4 exactly 5", EvaluationInput{}, BehaviorState{DeviceIdentityCount: 5, SubnetIdentityCount: 5}},
		{"R6 exactly 3", EvaluationInput{}, BehaviorState{CardIdentityCount: 3}},
		{"R7 only once", EvaluationInput{}, BehaviorState{SeatRepeatCount: 1}},
	}
	for _, c := range quiet {
		t.Run(c.name, func(t *testing.T) {
			score, hits := EvaluateRules(c.in, c.st, th)
			if score != 0 || len(hits) != 0 {
				t.Fatalf("expected no hits, got score=%v hits=%+v", score, hits)
			}
		})
	}
}

func TestEvaluateRules_ScoreSumsWithoutClampBelowOne(t *testing.T) {
	in := EvaluationInput{Signals: Signals{RenderToClickMs: 50, WebDriver: true}}
	score, hits := EvaluateRules(in, BehaviorState{}, DefaultThresholds())
	if score != 0.7 || len(hits) != 2 {
		t.Fatalf("expected R2+R5=0.7 with 2 hits, got %v %+v", score, hits)
	}
}

func TestClassify_BoundariesAndShadowMatrix(t *testing.T) {
	th := DefaultThresholds()
	cases := []struct {
		name     string
		score    float64
		verified bool
		mode     Mode
		raw, eff Action
	}{
		{"just below challenge", 0.2999, false, ModeEnforce, ActionAllow, ActionAllow},
		{"challenge boundary 0.30", 0.30, false, ModeEnforce, ActionChallenge, ActionChallenge},
		{"slow lane boundary 0.60", 0.60, false, ModeEnforce, ActionSlowLane, ActionSlowLane},
		{"slow lane stays slow even if verified", 0.60, true, ModeEnforce, ActionSlowLane, ActionSlowLane},
		{"0.85 is still slow lane (block is > 0.85)", 0.85, false, ModeEnforce, ActionSlowLane, ActionSlowLane},
		{"just above 0.85 blocks", 0.8501, false, ModeEnforce, ActionBlock, ActionBlock},
		{"shadow challenge becomes slow lane", 0.45, false, ModeShadow, ActionChallenge, ActionSlowLane},
		{"shadow allow unchanged", 0.10, false, ModeShadow, ActionAllow, ActionAllow},
		{"shadow slow lane unchanged", 0.70, false, ModeShadow, ActionSlowLane, ActionSlowLane},
		{"shadow verified challenge allows", 0.45, true, ModeShadow, ActionAllow, ActionAllow},
		{"off mode always allows effective", 0.45, false, ModeOff, ActionChallenge, ActionAllow},
		{"unknown mode behaves as enforce", 0.90, false, Mode("weird"), ActionBlock, ActionBlock},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw, eff := Classify(c.score, c.verified, th, c.mode)
			if raw != c.raw || eff != c.eff {
				t.Fatalf("got %s/%s want %s/%s", raw, eff, c.raw, c.eff)
			}
		})
	}
}

func TestParseSignals_AllFieldsAndEdgeCases(t *testing.T) {
	if s := ParseSignals(nil); s != (Signals{}) {
		t.Fatalf("nil map must give zero Signals, got %+v", s)
	}
	if s := ParseSignals(map[string]any{}); s != (Signals{}) {
		t.Fatalf("empty map must give zero Signals, got %+v", s)
	}

	s := ParseSignals(map[string]any{
		"render_to_click_ms":  int64(90),
		"mouse_moves":         int(3),
		"scroll_events":       float64(4),
		"has_webgl":           false,
		"webdriver":           true,
		"timezone_offset_min": float64(0),
		"expected_tz_offset":  " -420 ",
		"font_count":          float64(12),
		"seat_sequence_hash":  "  seq  ",
		"card_hash":           " card ",
	})
	if s.RenderToClickMs != 90 || s.MouseMoves != 3 || s.ScrollEvents != 4 || !s.HasInteraction {
		t.Fatalf("numeric fields wrong: %+v", s)
	}
	if s.HasWebGL == nil || *s.HasWebGL || !s.WebDriver {
		t.Fatalf("bool fields wrong: %+v", s)
	}
	if s.TimezoneOffsetMin == nil || *s.TimezoneOffsetMin != 0 || s.ExpectedTZOffset == nil || *s.ExpectedTZOffset != -420 {
		t.Fatalf("timezone fields wrong: %+v", s)
	}
	if s.FontCount == nil || *s.FontCount != 12 {
		t.Fatalf("font_count wrong: %+v", s)
	}
	if s.SeatSequenceHash != "seq" || s.CardHash != "card" {
		t.Fatalf("hash fields must be trimmed: %+v", s)
	}

	// Gia tri sai kieu/khong parse duoc bi bo qua, khong lam bat co tuong tac.
	bad := ParseSignals(map[string]any{
		"mouse_moves":        "abc",
		"key_presses":        []int{1},
		"render_to_click_ms": true,
		"has_webgl":          "yes",
		"seat_sequence_hash": 5,
	})
	if bad.HasInteraction || bad.RenderToClickMs != 0 || bad.HasWebGL != nil || bad.SeatSequenceHash != "" {
		t.Fatalf("invalid values must be ignored, got %+v", bad)
	}
}

func TestSubnet24_IPv4IPv6AndInvalid(t *testing.T) {
	cases := map[string]string{
		" 10.1.2.3 ":               "10.1.2.0/24",
		"203.0.113.255":            "203.0.113.0/24",
		"2001:db8:abcd:12:1:2:3:4": "2001:db8:abcd::/48",
		"":                         "",
		"999.1.1.1":                "",
	}
	for in, want := range cases {
		if got := Subnet24(in); got != want {
			t.Errorf("Subnet24(%q)=%q want %q", in, got, want)
		}
	}
}
