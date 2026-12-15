package domain

import (
	"math"
	"strings"
)

// RuleID dinh danh 7 luat hanh vi R1-R7 (docs/01-nghiep-vu.md muc 2.5).
type RuleID string

const (
	RuleR1MachineRhythm    RuleID = "R1"
	RuleR2FastClick        RuleID = "R2"
	RuleR3NoInteraction    RuleID = "R3"
	RuleR4ClusteredActor   RuleID = "R4"
	RuleR5HeadlessUA       RuleID = "R5"
	RuleR6SharedCard       RuleID = "R6"
	RuleR7RepeatedSeatFlow RuleID = "R7"
)

// RuleHit ghi nhan mot luat da kich hoat de phuc vu giai thich va khieu nai (BR-B1).
type RuleHit struct {
	ID     RuleID
	Weight float64
	Reason string
}

// Thresholds cau hinh nguong cho tung luat va 4 tang hanh dong.
type Thresholds struct {
	RenderToClickMinMs      int64
	RequestVarianceMaxMs    float64
	RequestMeanMaxMs        float64
	R4IdentityThreshold     int
	R6CardIdentityThreshold int
	R7SeatRepeatThreshold   int
	ChallengeScoreMin       float64
	SlowLaneScoreMin        float64
	BlockScoreMin           float64
}

func DefaultThresholds() Thresholds {
	return Thresholds{
		RenderToClickMinMs:      120,
		RequestVarianceMaxMs:    15,
		RequestMeanMaxMs:        2000,
		R4IdentityThreshold:     5,
		R6CardIdentityThreshold: 3,
		R7SeatRepeatThreshold:   2,
		ChallengeScoreMin:       0.30,
		SlowLaneScoreMin:        0.60,
		BlockScoreMin:           0.85,
	}
}

// EvaluateRules cham diem doc lap cac luat R1..R7 tren tin hieu vao va trang thai cua so.
func EvaluateRules(in EvaluationInput, st BehaviorState, th Thresholds) (float64, []RuleHit) {
	if st.Unblocked {
		return 0, nil
	}

	var hits []RuleHit
	if isMachineRhythm(st.RequestTimestampsMs, th.RequestVarianceMaxMs, th.RequestMeanMaxMs) {
		hits = append(hits, RuleHit{
			ID:     RuleR1MachineRhythm,
			Weight: 0.35,
			Reason: "phuong sai khoang cach giua cac request qua thap (nhip may)",
		})
	}
	if in.Signals.RenderToClickMs > 0 && in.Signals.RenderToClickMs < th.RenderToClickMinMs {
		hits = append(hits, RuleHit{
			ID:     RuleR2FastClick,
			Weight: 0.35,
			Reason: "thoi gian tu render toi click nho hon nguong sinh hoc 120ms",
		})
	}
	if in.Signals.HasInteraction &&
		in.Signals.MouseMoves == 0 && in.Signals.KeyPresses == 0 && in.Signals.ScrollEvents == 0 {
		hits = append(hits, RuleHit{
			ID:     RuleR3NoInteraction,
			Weight: 0.25,
			Reason: "khong co tuong tac chuot, cuon hoac ban phim truoc khi submit",
		})
	}
	if st.DeviceIdentityCount > th.R4IdentityThreshold || st.SubnetIdentityCount > th.R4IdentityThreshold {
		hits = append(hits, RuleHit{
			ID:     RuleR4ClusteredActor,
			Weight: 0.40,
			Reason: "nhieu identity dung chung device_fingerprint hoac dai IP /24 trong 5 phut",
		})
	}
	if isHeadlessOrAbnormalUA(in.UserAgent, in.Signals) {
		hits = append(hits, RuleHit{
			ID:     RuleR5HeadlessUA,
			Weight: 0.35,
			Reason: "dau hieu headless browser hoac User-Agent bat thuong",
		})
	}
	if st.CardIdentityCount > th.R6CardIdentityThreshold {
		hits = append(hits, RuleHit{
			ID:     RuleR6SharedCard,
			Weight: 0.45,
			Reason: "cung the thanh toan duoc dung cho qua nhieu identity",
		})
	}
	if st.SeatRepeatCount >= th.R7SeatRepeatThreshold {
		hits = append(hits, RuleHit{
			ID:     RuleR7RepeatedSeatFlow,
			Weight: 0.30,
			Reason: "lap lai chinh xac chuoi thao tac chon ghe qua nhieu phien",
		})
	}

	var score float64
	for _, h := range hits {
		score += h.Weight
	}
	if score > 1.0 {
		score = 1.0
	}
	return math.Round(score*1000) / 1000, hits
}

func isMachineRhythm(timestamps []int64, maxStddevMs, maxMeanMs float64) bool {
	if len(timestamps) < 4 {
		return false
	}
	deltas := make([]float64, 0, len(timestamps)-1)
	var sum float64
	for i := 1; i < len(timestamps); i++ {
		d := float64(timestamps[i] - timestamps[i-1])
		if d < 0 {
			continue
		}
		deltas = append(deltas, d)
		sum += d
	}
	if len(deltas) < 3 {
		return false
	}
	mean := sum / float64(len(deltas))
	if mean > maxMeanMs {
		return false
	}
	var sq float64
	for _, d := range deltas {
		diff := d - mean
		sq += diff * diff
	}
	stddev := math.Sqrt(sq / float64(len(deltas)))
	return stddev <= maxStddevMs
}

func isHeadlessOrAbnormalUA(ua string, s Signals) bool {
	if s.WebDriver {
		return true
	}
	if s.HasWebGL != nil && !*s.HasWebGL {
		return true
	}
	if s.FontCount != nil && *s.FontCount > 0 && *s.FontCount < 5 {
		return true
	}
	if s.TimezoneOffsetMin != nil && s.ExpectedTZOffset != nil && *s.TimezoneOffsetMin != *s.ExpectedTZOffset {
		return true
	}
	low := strings.ToLower(strings.TrimSpace(ua))
	if low == "" {
		return false
	}
	for _, marker := range []string{"headless", "playwright", "puppeteer", "selenium", "python-requests", "curl/", "go-http-client"} {
		if strings.Contains(low, marker) {
			return true
		}
	}
	return false
}
