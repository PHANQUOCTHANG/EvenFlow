package domain

import (
	"errors"
	"time"
)

// WaitlistStatus la trang thai tra ve khi khach dang ky danh sach cho (BR-Q6).
const WaitlistStatusJoined = "WAITLISTED"

var (
	// ErrWaitlistNotSoldOut tra ve khi su kien chua het ve han (meta.sold_out != 1).
	ErrWaitlistNotSoldOut = errors.New("su kien chua het ve han")
	// ErrWaitlistUnavailable tra ve khi kho luu waitlist chua duoc cau hinh.
	ErrWaitlistUnavailable = errors.New("waitlist chua san sang")
)

// WaitlistEntry mo ta mot luot dang ky danh sach cho cua khach cho mot su kien.
// Khong chua PII tho (chi giu identity_id).
type WaitlistEntry struct {
	EventID       string
	IdentityID    string
	JoinedAt      time.Time
	AlreadyJoined bool
}
