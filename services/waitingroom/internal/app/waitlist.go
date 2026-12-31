package app

import (
	"context"
	"fmt"

	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

// SoldOutChecker kiem tra su kien da het ve han hay chua (BR-Q6: meta.sold_out == "1").
type SoldOutChecker interface {
	IsSoldOut(ctx context.Context, eventID string) (bool, error)
}

// WaitlistRepo luu dang ky waitlist mot cach idempotent theo (event_id, identity_id).
type WaitlistRepo interface {
	JoinWaitlist(ctx context.Context, eventID, identityID string) (domain.WaitlistEntry, error)
}

// WaitlistService dieu phoi dang ky waitlist sau khi su kien da SOLD_OUT (EVF-59, BR-Q6).
type WaitlistService struct {
	soldOut SoldOutChecker
	repo    WaitlistRepo
}

func NewWaitlistService(soldOut SoldOutChecker, repo WaitlistRepo) *WaitlistService {
	return &WaitlistService{soldOut: soldOut, repo: repo}
}

// Join dang ky identity vao waitlist cua eventID neu su kien thuc su da SOLD_OUT.
// Thao tac idempotent: goi lai tra ve dung ban ghi cu voi AlreadyJoined = true.
func (s *WaitlistService) Join(ctx context.Context, eventID, identityID string) (domain.WaitlistEntry, error) {
	if s == nil || s.repo == nil || s.soldOut == nil {
		return domain.WaitlistEntry{}, domain.ErrWaitlistUnavailable
	}
	soldOut, err := s.soldOut.IsSoldOut(ctx, eventID)
	if err != nil {
		return domain.WaitlistEntry{}, fmt.Errorf("kiem tra trang thai sold_out: %w", err)
	}
	if !soldOut {
		return domain.WaitlistEntry{}, domain.ErrWaitlistNotSoldOut
	}
	entry, err := s.repo.JoinWaitlist(ctx, eventID, identityID)
	if err != nil {
		return domain.WaitlistEntry{}, fmt.Errorf("luu waitlist: %w", err)
	}
	return entry, nil
}
