package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/waitingroom/internal/app"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

type fakeSoldOutChecker struct {
	soldOut bool
	err     error
	calls   int
}

func (f *fakeSoldOutChecker) IsSoldOut(_ context.Context, _ string) (bool, error) {
	f.calls++
	return f.soldOut, f.err
}

type fakeWaitlistRepo struct {
	entry domain.WaitlistEntry
	err   error
	calls int
	ev    string
	id    string
}

func (f *fakeWaitlistRepo) JoinWaitlist(_ context.Context, eventID, identityID string) (domain.WaitlistEntry, error) {
	f.calls++
	f.ev = eventID
	f.id = identityID
	if f.err != nil {
		return domain.WaitlistEntry{}, f.err
	}
	return f.entry, nil
}

func TestWaitlistService_Join(t *testing.T) {
	joinedAt := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

	t.Run("chua cau hinh repo thi tra ErrWaitlistUnavailable", func(t *testing.T) {
		svc := app.NewWaitlistService(&fakeSoldOutChecker{soldOut: true}, nil)
		if _, err := svc.Join(context.Background(), "ev-1", "id-1"); !errors.Is(err, domain.ErrWaitlistUnavailable) {
			t.Fatalf("err = %v, muon ErrWaitlistUnavailable", err)
		}
	})

	t.Run("service nil thi tra ErrWaitlistUnavailable", func(t *testing.T) {
		var svc *app.WaitlistService
		if _, err := svc.Join(context.Background(), "ev-1", "id-1"); !errors.Is(err, domain.ErrWaitlistUnavailable) {
			t.Fatalf("err = %v, muon ErrWaitlistUnavailable", err)
		}
	})

	t.Run("chua het ve han thi tu choi va khong ghi repo", func(t *testing.T) {
		checker := &fakeSoldOutChecker{soldOut: false}
		repo := &fakeWaitlistRepo{}
		svc := app.NewWaitlistService(checker, repo)

		if _, err := svc.Join(context.Background(), "ev-1", "id-1"); !errors.Is(err, domain.ErrWaitlistNotSoldOut) {
			t.Fatalf("err = %v, muon ErrWaitlistNotSoldOut", err)
		}
		if repo.calls != 0 {
			t.Fatalf("repo duoc goi %d lan khi chua sold out", repo.calls)
		}
	})

	t.Run("loi doc redis thi tra loi va khong ghi repo", func(t *testing.T) {
		wantErr := errors.New("redis timeout")
		checker := &fakeSoldOutChecker{err: wantErr}
		repo := &fakeWaitlistRepo{}
		svc := app.NewWaitlistService(checker, repo)

		if _, err := svc.Join(context.Background(), "ev-1", "id-1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, muon %v", err, wantErr)
		}
		if repo.calls != 0 {
			t.Fatalf("repo duoc goi %d lan khi redis loi", repo.calls)
		}
	})

	t.Run("het ve han thi luu lan dau thanh cong", func(t *testing.T) {
		checker := &fakeSoldOutChecker{soldOut: true}
		repo := &fakeWaitlistRepo{entry: domain.WaitlistEntry{
			EventID: "ev-1", IdentityID: "id-1", JoinedAt: joinedAt, AlreadyJoined: false,
		}}
		svc := app.NewWaitlistService(checker, repo)

		got, err := svc.Join(context.Background(), "ev-1", "id-1")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if got.EventID != "ev-1" || got.IdentityID != "id-1" || got.AlreadyJoined || !got.JoinedAt.Equal(joinedAt) {
			t.Fatalf("got = %+v", got)
		}
		if repo.calls != 1 || repo.ev != "ev-1" || repo.id != "id-1" {
			t.Fatalf("repo calls=%d ev=%s id=%s", repo.calls, repo.ev, repo.id)
		}
	})

	t.Run("dang ky trung tra AlreadyJoined true", func(t *testing.T) {
		checker := &fakeSoldOutChecker{soldOut: true}
		repo := &fakeWaitlistRepo{entry: domain.WaitlistEntry{
			EventID: "ev-1", IdentityID: "id-1", JoinedAt: joinedAt, AlreadyJoined: true,
		}}
		svc := app.NewWaitlistService(checker, repo)

		got, err := svc.Join(context.Background(), "ev-1", "id-1")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !got.AlreadyJoined || !got.JoinedAt.Equal(joinedAt) {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("loi ghi repo duoc truyen len", func(t *testing.T) {
		wantErr := errors.New("db down")
		checker := &fakeSoldOutChecker{soldOut: true}
		repo := &fakeWaitlistRepo{err: wantErr}
		svc := app.NewWaitlistService(checker, repo)

		if _, err := svc.Join(context.Background(), "ev-1", "id-1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, muon %v", err, wantErr)
		}
	})
}
