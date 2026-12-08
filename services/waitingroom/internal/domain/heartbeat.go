package domain

import "time"

const (
	// DefaultDisconnectAfter la nguong coi phien QUEUED da mat ket noi (EVF-58).
	DefaultDisconnectAfter = 90 * time.Second
	// DefaultGracePeriod la thoi gian giu cho them sau khi mat ket noi (5 phut).
	DefaultGracePeriod = 5 * time.Minute
	// HeartbeatInterval là nhip khuyen nghi client gui heartbeat (30s < 90s).
	HeartbeatInterval = 30 * time.Second
)

// GraceDeadlineMs tinh moc thoi gian het han giu cho (ms) tu thoi diem heartbeat hien tai.
func GraceDeadlineMs(now time.Time) int64 {
	return now.Add(DefaultDisconnectAfter + DefaultGracePeriod).UnixMilli()
}

// ConnectionHealth bieu dien ket qua danh gia thoi gian giu cho cua mot phien QUEUED.
type ConnectionHealth struct {
	State            State
	Disconnected     bool
	GraceExpiresAtMs int64
	RemainingGraceMs int64
}

// EvaluateConnection tinh trang thai ket noi tu moc lastSeenMs va nowMs.
//
// Quy tac EVF-58:
//   - <= 90s khong co tin hieu -> ACTIVE (van dang ket noi)
//   - (90s .. 90s + 5m]       -> GRACE_HELD (giu nguyen rank cho khach quay lai)
//   - > 90s + 5m               -> DROPPED (bi loai khoi hang, phai join lai)
func EvaluateConnection(lastSeenMs, disconnectAfterMs, graceMs, nowMs int64) ConnectionHealth {
	if disconnectAfterMs <= 0 {
		disconnectAfterMs = DefaultDisconnectAfter.Milliseconds()
	}
	if graceMs <= 0 {
		graceMs = DefaultGracePeriod.Milliseconds()
	}
	deadlineMs := lastSeenMs + disconnectAfterMs + graceMs
	idleMs := nowMs - lastSeenMs
	switch {
	case idleMs > disconnectAfterMs+graceMs:
		return ConnectionHealth{
			State:            StateDropped,
			Disconnected:     true,
			GraceExpiresAtMs: deadlineMs,
			RemainingGraceMs: 0,
		}
	case idleMs > disconnectAfterMs:
		return ConnectionHealth{
			State:            StateQueued,
			Disconnected:     true,
			GraceExpiresAtMs: deadlineMs,
			RemainingGraceMs: deadlineMs - nowMs,
		}
	default:
		return ConnectionHealth{
			State:            StateQueued,
			Disconnected:     false,
			GraceExpiresAtMs: deadlineMs,
			RemainingGraceMs: deadlineMs - nowMs,
		}
	}
}
