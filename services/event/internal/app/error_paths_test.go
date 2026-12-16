package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/app"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/port"
	"github.com/google/uuid"
)

// ---------- helper & fake mo rong (khong sua fakes_test.go) ----------

var errBoom = errors.New("boom")

// tierFailRepo ep loi o AddTier / UpdateTier de kiem tra use case khong nuot loi luu tier.
type tierFailRepo struct {
	*fakeEventRepo
	addTierErr, updateTierErr error
}

func (r *tierFailRepo) AddTier(ctx context.Context, tier *domain.TicketTier) error {
	if r.addTierErr != nil {
		return r.addTierErr
	}
	return r.fakeEventRepo.AddTier(ctx, tier)
}

func (r *tierFailRepo) UpdateTier(ctx context.Context, tier *domain.TicketTier) error {
	if r.updateTierErr != nil {
		return r.updateTierErr
	}
	return r.fakeEventRepo.UpdateTier(ctx, tier)
}

// queueFailModRepo ep ListNeedsHuman loi.
type queueFailModRepo struct {
	*fakeModerationRepo
	listErr error
}

func (r *queueFailModRepo) ListNeedsHuman(ctx context.Context) ([]*domain.ModerationReview, error) {
	return nil, r.listErr
}

// seedEvent tao su kien o trang thai cho truoc (mo ban sau 2 gio, dien ra sau 48 gio), 1 tier hop le.
func seedEvent(t *testing.T, repo *fakeEventRepo, organizer uuid.UUID, status domain.EventStatus) *domain.Event {
	t.Helper()
	now := time.Now().UTC()
	evt, err := domain.NewEvent(organizer, "ev-"+uuid.NewString()[:8], "Show", "Mo ta", "San van dong",
		now.Add(48*time.Hour), now.Add(2*time.Hour), nil)
	if err != nil {
		t.Fatal(err)
	}
	evt.Tiers = []domain.TicketTier{{ID: uuid.New(), EventID: evt.ID, Name: "GA", PriceCents: 1000, Quota: 10, BucketCount: 32}}
	evt.Status = status
	repo.events[evt.ID] = evt
	repo.tiers[evt.ID] = append([]domain.TicketTier(nil), evt.Tiers...)
	return evt
}

// ---------- TransitionState ----------

func TestTransitionState_LoiVaBienGioi(t *testing.T) {
	ctx := context.Background()
	org := uuid.New()
	now := time.Now().UTC()

	type op struct {
		name string
		run  func(uc app.TransitionStateUseCase, id uuid.UUID) (*domain.Event, error)
	}
	ops := []op{
		{"SubmitForReview", func(uc app.TransitionStateUseCase, id uuid.UUID) (*domain.Event, error) {
			return uc.SubmitForReview(ctx, id, org)
		}},
		{"Approve", func(uc app.TransitionStateUseCase, id uuid.UUID) (*domain.Event, error) {
			return uc.Approve(ctx, id, now)
		}},
		{"Reject", func(uc app.TransitionStateUseCase, id uuid.UUID) (*domain.Event, error) { return uc.Reject(ctx, id) }},
		{"Publish", func(uc app.TransitionStateUseCase, id uuid.UUID) (*domain.Event, error) {
			return uc.Publish(ctx, id, now.Add(24*time.Hour))
		}},
		{"CloseSale", func(uc app.TransitionStateUseCase, id uuid.UUID) (*domain.Event, error) {
			return uc.CloseSale(ctx, id, now, "ops")
		}},
		{"Cancel", func(uc app.TransitionStateUseCase, id uuid.UUID) (*domain.Event, error) {
			return uc.Cancel(ctx, id, org)
		}},
	}

	for _, o := range ops {
		t.Run(o.name+" su kien khong ton tai", func(t *testing.T) {
			uc := app.NewTransitionStateUseCase(newFakeRepo())
			if _, err := o.run(uc, uuid.New()); !errors.Is(err, domain.ErrEventNotFound) {
				t.Fatalf("err = %v, muon ErrEventNotFound", err)
			}
		})
	}

	// Trang thai hien tai khong cho phep buoc nay -> ErrInvalidStateTransition.
	wrongState := map[string]domain.EventStatus{
		"Approve":   domain.StatusDraft,
		"Reject":    domain.StatusDraft,
		"Publish":   domain.StatusDraft,
		"CloseSale": domain.StatusScheduled,
		"Cancel":    domain.StatusCompleted,
	}
	for _, o := range ops {
		st, ok := wrongState[o.name]
		if !ok {
			continue
		}
		t.Run(o.name+" sai trang thai "+string(st), func(t *testing.T) {
			repo := newFakeRepo()
			evt := seedEvent(t, repo, org, st)
			if _, err := o.run(app.NewTransitionStateUseCase(repo), evt.ID); !errors.Is(err, domain.ErrInvalidStateTransition) {
				t.Fatalf("err = %v, muon ErrInvalidStateTransition", err)
			}
			if len(repo.outbox) != 0 {
				t.Fatalf("khong duoc ghi outbox khi chuyen trang thai bi tu choi: %+v", repo.outbox)
			}
		})
	}

	// Loi ghi DB phai duoc tra ve (khong nuot).
	okState := map[string]domain.EventStatus{
		"SubmitForReview": domain.StatusDraft,
		"Approve":         domain.StatusPendingReview,
		"Reject":          domain.StatusPendingReview,
		"Publish":         domain.StatusScheduled,
		"CloseSale":       domain.StatusOnSale,
		"Cancel":          domain.StatusOnSale,
	}
	for _, o := range ops {
		t.Run(o.name+" loi luu DB duoc tra ve", func(t *testing.T) {
			repo := newFakeRepo()
			evt := seedEvent(t, repo, org, okState[o.name])
			repo.updateErr = errBoom
			if _, err := o.run(app.NewTransitionStateUseCase(repo), evt.ID); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, muon errBoom", err)
			}
			if len(repo.outbox) != 0 {
				t.Fatalf("giao dich loi thi khong duoc co outbox: %+v", repo.outbox)
			}
		})
	}
}

func TestTransitionState_ChuSuKienMoiDuocNopVaHuy(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	owner := uuid.New()
	stranger := uuid.New()
	uc := app.NewTransitionStateUseCase(repo)

	draft := seedEvent(t, repo, owner, domain.StatusDraft)
	if _, err := uc.SubmitForReview(ctx, draft.ID, stranger); !errors.Is(err, domain.ErrUnauthorizedOrganizer) {
		t.Fatalf("SubmitForReview nguoi la: %v", err)
	}
	if draft.Status != domain.StatusDraft {
		t.Fatalf("trang thai bi doi: %s", draft.Status)
	}

	onSale := seedEvent(t, repo, owner, domain.StatusOnSale)
	if _, err := uc.Cancel(ctx, onSale.ID, stranger); !errors.Is(err, domain.ErrUnauthorizedOrganizer) {
		t.Fatalf("Cancel nguoi la: %v", err)
	}
	if onSale.Status != domain.StatusOnSale || len(repo.outbox) != 0 {
		t.Fatalf("nguoi la khong duoc huy: status=%s outbox=%d", onSale.Status, len(repo.outbox))
	}
}

func TestTransitionState_HuySuKienPhatOutboxHoanTien(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	owner := uuid.New()
	evt := seedEvent(t, repo, owner, domain.StatusOnSale)

	got, err := app.NewTransitionStateUseCase(repo).Cancel(ctx, evt.ID, owner)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.StatusCancelled {
		t.Fatalf("status = %s", got.Status)
	}
	if len(repo.outbox) != 1 {
		t.Fatalf("outbox = %d, muon 1", len(repo.outbox))
	}
	m := repo.outbox[0]
	if m.RoutingKey != app.EventCancelledRoutingKey || m.AggregateType != app.OutboxAggregateEvent || m.AggregateID != evt.ID {
		t.Fatalf("outbox sai: %+v", m)
	}
	p := m.Payload.(map[string]any)
	if p["event_id"] != evt.ID.String() || p["event_title"] != "Show" || p["status"] != "CANCELLED" {
		t.Fatalf("payload sai: %+v", p)
	}
	if _, err := time.Parse(time.RFC3339, p["cancelled_at"].(string)); err != nil {
		t.Fatalf("cancelled_at khong phai RFC3339: %v", err)
	}
}

func TestTransitionState_ApproveVaPublishTheoGioMoBan(t *testing.T) {
	ctx := context.Background()
	org := uuid.New()

	t.Run("duyet sat gio mo ban vi pham BR-E2", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, org, domain.StatusPendingReview)
		// Mo ban sau 2h; duyet vao luc cach T0 chi 10 phut (< 30 phut).
		late := evt.SaleStartAt.Add(-10 * time.Minute)
		if _, err := app.NewTransitionStateUseCase(repo).Approve(ctx, evt.ID, late); !errors.Is(err, domain.ErrSaleStartTimeTooEarly) {
			t.Fatalf("err = %v", err)
		}
		if evt.Status != domain.StatusPendingReview {
			t.Fatalf("status = %s", evt.Status)
		}
	})

	t.Run("chua den T0 khong mo ban duoc", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, org, domain.StatusScheduled)
		if _, err := app.NewTransitionStateUseCase(repo).Publish(ctx, evt.ID, evt.SaleStartAt.Add(-time.Second)); !errors.Is(err, domain.ErrInvalidStateTransition) {
			t.Fatalf("err = %v", err)
		}
		if evt.Status != domain.StatusScheduled {
			t.Fatalf("status = %s", evt.Status)
		}
	})

	t.Run("dung T0 thi mo ban", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, org, domain.StatusScheduled)
		got, err := app.NewTransitionStateUseCase(repo).Publish(ctx, evt.ID, evt.SaleStartAt)
		if err != nil || got.Status != domain.StatusOnSale {
			t.Fatalf("got %v, err %v", got, err)
		}
	})
}

func TestTransitionState_NopDuyetKhongCoTierHopLe(t *testing.T) {
	repo := newFakeRepo()
	org := uuid.New()
	evt := seedEvent(t, repo, org, domain.StatusDraft)
	evt.Tiers = nil
	repo.tiers[evt.ID] = nil

	if _, err := app.NewTransitionStateUseCase(repo).SubmitForReview(context.Background(), evt.ID, org); !errors.Is(err, domain.ErrNoValidTicketTiers) {
		t.Fatalf("err = %v, muon ErrNoValidTicketTiers (BR-E1)", err)
	}
	if len(repo.outbox) != 0 {
		t.Fatal("khong duoc tao job kiem duyet khi nop that bai")
	}
}

// ---------- ManageTiers ----------

func TestManageTiers_AddTier_LoiVaRangBuoc(t *testing.T) {
	ctx := context.Background()
	org := uuid.New()

	newUC := func(t *testing.T, status domain.EventStatus) (app.ManageTiersUseCase, *tierFailRepo, *domain.Event) {
		repo := &tierFailRepo{fakeEventRepo: newFakeRepo()}
		evt := seedEvent(t, repo.fakeEventRepo, org, status)
		return app.NewManageTiersUseCase(repo), repo, evt
	}

	t.Run("su kien khong ton tai", func(t *testing.T) {
		uc, _, _ := newUC(t, domain.StatusDraft)
		if _, err := uc.AddTier(ctx, app.AddTierInput{EventID: uuid.New(), OrganizerID: org, Name: "VIP", Quota: 1}); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("khong phai chu su kien", func(t *testing.T) {
		uc, repo, evt := newUC(t, domain.StatusDraft)
		if _, err := uc.AddTier(ctx, app.AddTierInput{EventID: evt.ID, OrganizerID: uuid.New(), Name: "VIP", Quota: 1}); !errors.Is(err, domain.ErrUnauthorizedOrganizer) {
			t.Fatalf("err = %v", err)
		}
		if len(repo.tiers[evt.ID]) != 1 {
			t.Fatal("tier khong duoc them")
		}
	})
	t.Run("tier khong hop le", func(t *testing.T) {
		uc, _, evt := newUC(t, domain.StatusDraft)
		tests := []struct {
			in   app.AddTierInput
			want error
		}{
			{app.AddTierInput{Name: "VIP", PriceCents: -1, Quota: 5}, domain.ErrInvalidPrice},
			{app.AddTierInput{Name: "VIP", PriceCents: 1, Quota: 0}, domain.ErrInvalidQuota},
		}
		for _, tc := range tests {
			tc.in.EventID, tc.in.OrganizerID = evt.ID, org
			if _, err := uc.AddTier(ctx, tc.in); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, muon %v", err, tc.want)
			}
		}
	})
	t.Run("trung ten hang ve (khong phan biet hoa thuong)", func(t *testing.T) {
		uc, _, evt := newUC(t, domain.StatusDraft)
		if _, err := uc.AddTier(ctx, app.AddTierInput{EventID: evt.ID, OrganizerID: org, Name: "ga", PriceCents: 1, Quota: 5}); !errors.Is(err, domain.ErrDuplicateTierName) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("khong them tier khi dang ON_SALE", func(t *testing.T) {
		uc, repo, evt := newUC(t, domain.StatusOnSale)
		if _, err := uc.AddTier(ctx, app.AddTierInput{EventID: evt.ID, OrganizerID: org, Name: "VIP", PriceCents: 1, Quota: 5}); !errors.Is(err, domain.ErrEventNotEditable) {
			t.Fatalf("err = %v", err)
		}
		if len(repo.tiers[evt.ID]) != 1 {
			t.Fatal("tier khong duoc luu")
		}
	})
	t.Run("loi luu tier duoc tra ve", func(t *testing.T) {
		uc, repo, evt := newUC(t, domain.StatusDraft)
		repo.addTierErr = errBoom
		if _, err := uc.AddTier(ctx, app.AddTierInput{EventID: evt.ID, OrganizerID: org, Name: "VIP", PriceCents: 1, Quota: 5}); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestManageTiers_UpdateTierQuota_LoiVaBRE3(t *testing.T) {
	ctx := context.Background()
	org := uuid.New()

	setup := func(t *testing.T, status domain.EventStatus) (app.ManageTiersUseCase, *tierFailRepo, *domain.Event) {
		repo := &tierFailRepo{fakeEventRepo: newFakeRepo()}
		evt := seedEvent(t, repo.fakeEventRepo, org, status)
		return app.NewManageTiersUseCase(repo), repo, evt
	}

	t.Run("su kien khong ton tai", func(t *testing.T) {
		uc, _, _ := setup(t, domain.StatusDraft)
		if _, err := uc.UpdateTierQuota(ctx, app.UpdateTierQuotaInput{EventID: uuid.New(), OrganizerID: org, TierID: uuid.New(), NewQuota: 5}); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("khong phai chu su kien", func(t *testing.T) {
		uc, _, evt := setup(t, domain.StatusDraft)
		if _, err := uc.UpdateTierQuota(ctx, app.UpdateTierQuotaInput{EventID: evt.ID, OrganizerID: uuid.New(), TierID: evt.Tiers[0].ID, NewQuota: 50}); !errors.Is(err, domain.ErrUnauthorizedOrganizer) {
			t.Fatalf("err = %v", err)
		}
		if evt.Tiers[0].Quota != 10 {
			t.Fatal("quota bi doi")
		}
	})
	t.Run("hang ve khong ton tai", func(t *testing.T) {
		uc, _, evt := setup(t, domain.StatusDraft)
		if _, err := uc.UpdateTierQuota(ctx, app.UpdateTierQuotaInput{EventID: evt.ID, OrganizerID: org, TierID: uuid.New(), NewQuota: 5}); !errors.Is(err, domain.ErrTierNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("BR-E3 cam giam quota khi ON_SALE", func(t *testing.T) {
		uc, repo, evt := setup(t, domain.StatusOnSale)
		_, err := uc.UpdateTierQuota(ctx, app.UpdateTierQuotaInput{EventID: evt.ID, OrganizerID: org, TierID: evt.Tiers[0].ID, NewQuota: 9})
		if !errors.Is(err, domain.ErrCannotReduceQuotaOnSale) {
			t.Fatalf("err = %v", err)
		}
		if repo.tiers[evt.ID][0].Quota != 10 {
			t.Fatal("quota trong repo bi doi")
		}
	})
	t.Run("ON_SALE duoc tang quota va luu tier", func(t *testing.T) {
		uc, repo, evt := setup(t, domain.StatusOnSale)
		tier, err := uc.UpdateTierQuota(ctx, app.UpdateTierQuotaInput{EventID: evt.ID, OrganizerID: org, TierID: evt.Tiers[0].ID, NewQuota: 25})
		if err != nil {
			t.Fatal(err)
		}
		if tier.Quota != 25 || repo.tiers[evt.ID][0].Quota != 25 {
			t.Fatalf("quota = %d / repo %d, muon 25", tier.Quota, repo.tiers[evt.ID][0].Quota)
		}
	})
	t.Run("SOLD_OUT tang quota thi tu quay lai ON_SALE va luu", func(t *testing.T) {
		uc, repo, evt := setup(t, domain.StatusSoldOut)
		if _, err := uc.UpdateTierQuota(ctx, app.UpdateTierQuotaInput{EventID: evt.ID, OrganizerID: org, TierID: evt.Tiers[0].ID, NewQuota: 11}); err != nil {
			t.Fatal(err)
		}
		if repo.events[evt.ID].Status != domain.StatusOnSale {
			t.Fatalf("status = %s, muon ON_SALE", repo.events[evt.ID].Status)
		}
	})
	t.Run("loi luu tier duoc tra ve", func(t *testing.T) {
		uc, repo, evt := setup(t, domain.StatusDraft)
		repo.updateTierErr = errBoom
		if _, err := uc.UpdateTierQuota(ctx, app.UpdateTierQuotaInput{EventID: evt.ID, OrganizerID: org, TierID: evt.Tiers[0].ID, NewQuota: 20}); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
}

// ---------- GetEvent / UpdateEvent ----------

func TestGetEvent_KhongTimThayVaListPublic(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	org := uuid.New()
	uc := app.NewGetEventUseCase(repo)

	if _, err := uc.GetByID(ctx, uuid.New()); !errors.Is(err, domain.ErrEventNotFound) {
		t.Fatalf("GetByID: %v", err)
	}
	if _, err := uc.GetBySlug(ctx, "khong-co"); !errors.Is(err, domain.ErrEventNotFound) {
		t.Fatalf("GetBySlug: %v", err)
	}

	seedEvent(t, repo, org, domain.StatusDraft)
	seedEvent(t, repo, org, domain.StatusPendingReview)
	onSale := seedEvent(t, repo, org, domain.StatusOnSale)

	pub, err := uc.ListPublic(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(pub) != 1 || pub[0].ID != onSale.ID {
		t.Fatalf("ListPublic chi duoc tra su kien cong khai, nhan %d: %+v", len(pub), pub)
	}

	mine, err := uc.ListByOrganizer(ctx, org)
	if err != nil || len(mine) != 3 {
		t.Fatalf("ListByOrganizer = %d, err %v; muon 3 (moi trang thai)", len(mine), err)
	}
}

func TestUpdateEvent_LoiThuongGap(t *testing.T) {
	ctx := context.Background()
	org := uuid.New()
	start := time.Now().UTC().Add(72 * time.Hour)
	sale := time.Now().UTC().Add(5 * time.Hour)

	t.Run("khong ton tai", func(t *testing.T) {
		uc := app.NewUpdateEventUseCase(newFakeRepo())
		if _, err := uc.Execute(ctx, app.UpdateEventInput{EventID: uuid.New(), OrganizerID: org, Title: "x", StartsAt: start, SaleStartAt: sale}); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("dang ON_SALE khong duoc sua", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, org, domain.StatusOnSale)
		uc := app.NewUpdateEventUseCase(repo)
		if _, err := uc.Execute(ctx, app.UpdateEventInput{EventID: evt.ID, OrganizerID: org, Title: "Moi", StartsAt: start, SaleStartAt: sale}); !errors.Is(err, domain.ErrEventNotEditable) {
			t.Fatalf("err = %v", err)
		}
		if evt.Title != "Show" {
			t.Fatalf("tieu de bi doi: %q", evt.Title)
		}
	})
	t.Run("loi luu DB duoc tra ve", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, org, domain.StatusDraft)
		repo.updateErr = errBoom
		uc := app.NewUpdateEventUseCase(repo)
		if _, err := uc.Execute(ctx, app.UpdateEventInput{EventID: evt.ID, OrganizerID: org, Title: "Moi", StartsAt: start, SaleStartAt: sale}); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
}

// ---------- AI verdict (BR-E4) ----------

func TestHandleAiVerdict_NguongSuyDienBRE4(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		score       float64
		wantVerdict domain.AiVerdict
		wantStatus  domain.EventStatus
		wantAction  string
	}{
		{0.0, domain.VerdictAutoApproved, domain.StatusScheduled, "event.auto_approved"},
		{0.29, domain.VerdictAutoApproved, domain.StatusScheduled, "event.auto_approved"},
		{0.3, domain.VerdictNeedsHuman, domain.StatusPendingReview, "event.needs_human_review"},
		{0.8, domain.VerdictNeedsHuman, domain.StatusPendingReview, "event.needs_human_review"},
		{0.81, domain.VerdictAutoRejected, domain.StatusRejected, "event.auto_rejected"},
		{1.0, domain.VerdictAutoRejected, domain.StatusRejected, "event.auto_rejected"},
	}
	for _, tc := range tests {
		t.Run(string(tc.wantVerdict), func(t *testing.T) {
			repo := newFakeRepo()
			audit := newFakeAuditRepo()
			mod := newFakeModerationRepo()
			evt := createPendingEvent(t, repo)
			uc := app.NewHandleAiVerdictUseCase(repo, mod, audit)

			got, rev, err := uc.Execute(ctx, app.HandleAiVerdictInput{EventID: evt.ID, Score: tc.score})
			if err != nil {
				t.Fatal(err)
			}
			if rev.AiVerdict != tc.wantVerdict || got.Status != tc.wantStatus {
				t.Fatalf("verdict=%s status=%s, muon %s/%s", rev.AiVerdict, got.Status, tc.wantVerdict, tc.wantStatus)
			}
			if len(audit.logs) != 1 || audit.logs[0].Action != tc.wantAction || audit.logs[0].ActorType != "ai" {
				t.Fatalf("audit = %+v, muon action %s", audit.logs, tc.wantAction)
			}
			if mod.byEvent[evt.ID] == nil {
				t.Fatal("review chua duoc luu")
			}
		})
	}
}

func TestHandleAiVerdict_DiemNgoaiKhoangBiTuChoi(t *testing.T) {
	repo := newFakeRepo()
	evt := createPendingEvent(t, repo)
	uc := app.NewHandleAiVerdictUseCase(repo, newFakeModerationRepo(), newFakeAuditRepo())
	for _, s := range []float64{-0.01, 1.01} {
		if _, _, err := uc.Execute(context.Background(), app.HandleAiVerdictInput{EventID: evt.ID, Score: s}); !errors.Is(err, domain.ErrInvalidAiScore) {
			t.Fatalf("score %v: err = %v", s, err)
		}
	}
	if evt.Status != domain.StatusPendingReview {
		t.Fatalf("status = %s", evt.Status)
	}
}

func TestHandleAiVerdict_LoiHaTang(t *testing.T) {
	ctx := context.Background()

	t.Run("su kien khong ton tai", func(t *testing.T) {
		uc := app.NewHandleAiVerdictUseCase(newFakeRepo(), newFakeModerationRepo(), newFakeAuditRepo())
		if _, _, err := uc.Execute(ctx, app.HandleAiVerdictInput{EventID: uuid.New(), Score: 0.5}); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("loi luu review duoc tra ve va su kien khong bi doi", func(t *testing.T) {
		repo := newFakeRepo()
		evt := createPendingEvent(t, repo)
		mod := newFakeModerationRepo()
		mod.createErr = errBoom
		uc := app.NewHandleAiVerdictUseCase(repo, mod, newFakeAuditRepo())
		if _, _, err := uc.Execute(ctx, app.HandleAiVerdictInput{EventID: evt.ID, Score: 0.1}); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
		if evt.Status != domain.StatusPendingReview {
			t.Fatalf("status = %s", evt.Status)
		}
	})
	t.Run("AUTO_APPROVED nhung sale_start qua gan -> BR-E2", func(t *testing.T) {
		repo := newFakeRepo()
		evt := createPendingEvent(t, repo)
		evt.SaleStartAt = time.Now().UTC().Add(5 * time.Minute)
		uc := app.NewHandleAiVerdictUseCase(repo, newFakeModerationRepo(), newFakeAuditRepo())
		if _, _, err := uc.Execute(ctx, app.HandleAiVerdictInput{EventID: evt.ID, Score: 0.1}); !errors.Is(err, domain.ErrSaleStartTimeTooEarly) {
			t.Fatalf("err = %v", err)
		}
		if evt.Status != domain.StatusPendingReview {
			t.Fatalf("status = %s", evt.Status)
		}
	})
	t.Run("AUTO_APPROVED loi luu event", func(t *testing.T) {
		repo := newFakeRepo()
		evt := createPendingEvent(t, repo)
		repo.updateErr = errBoom
		uc := app.NewHandleAiVerdictUseCase(repo, newFakeModerationRepo(), newFakeAuditRepo())
		if _, _, err := uc.Execute(ctx, app.HandleAiVerdictInput{EventID: evt.ID, Score: 0.1}); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("AUTO_REJECTED khi su kien khong o PENDING_REVIEW", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, uuid.New(), domain.StatusDraft)
		uc := app.NewHandleAiVerdictUseCase(repo, newFakeModerationRepo(), newFakeAuditRepo())
		if _, _, err := uc.Execute(ctx, app.HandleAiVerdictInput{EventID: evt.ID, Score: 0.95}); !errors.Is(err, domain.ErrInvalidStateTransition) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("AUTO_REJECTED loi luu event", func(t *testing.T) {
		repo := newFakeRepo()
		evt := createPendingEvent(t, repo)
		repo.updateErr = errBoom
		uc := app.NewHandleAiVerdictUseCase(repo, newFakeModerationRepo(), newFakeAuditRepo())
		if _, _, err := uc.Execute(ctx, app.HandleAiVerdictInput{EventID: evt.ID, Score: 0.95}); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("khong cau hinh moderation/audit repo van xu ly duoc", func(t *testing.T) {
		repo := newFakeRepo()
		evt := createPendingEvent(t, repo)
		uc := app.NewHandleAiVerdictUseCase(repo, nil, nil)
		got, rev, err := uc.Execute(ctx, app.HandleAiVerdictInput{EventID: evt.ID, Score: 0.9, Reasons: []string{"spam"}})
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != domain.StatusRejected || rev.AiVerdict != domain.VerdictAutoRejected {
			t.Fatalf("status=%s verdict=%s", got.Status, rev.AiVerdict)
		}
	})
	t.Run("ly do tu choi duoc noi bang dau cham phay trong audit", func(t *testing.T) {
		repo := newFakeRepo()
		evt := createPendingEvent(t, repo)
		audit := newFakeAuditRepo()
		uc := app.NewHandleAiVerdictUseCase(repo, newFakeModerationRepo(), audit)
		if _, _, err := uc.Execute(ctx, app.HandleAiVerdictInput{EventID: evt.ID, Score: 0.9, Reasons: []string{"spam", "ngon tu"}}); err != nil {
			t.Fatal(err)
		}
		if r := audit.logs[0].Reason; r == nil || *r != "spam; ngon tu" {
			t.Fatalf("reason = %v", r)
		}
	})
}

// ---------- Moderator action / queue ----------

func TestModeratorAction_LoiVaRangBuoc(t *testing.T) {
	ctx := context.Background()
	modID := uuid.New()

	t.Run("Approve su kien khong ton tai", func(t *testing.T) {
		uc := app.NewModeratorActionUseCase(newFakeRepo(), nil, nil)
		if _, err := uc.Approve(ctx, app.ModeratorApproveInput{EventID: uuid.New(), ModeratorID: modID}); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("Approve su kien DRAFT bi tu choi", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, uuid.New(), domain.StatusDraft)
		uc := app.NewModeratorActionUseCase(repo, nil, nil)
		if _, err := uc.Approve(ctx, app.ModeratorApproveInput{EventID: evt.ID, ModeratorID: modID}); !errors.Is(err, domain.ErrInvalidStateTransition) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("Approve van phai theo BR-E2", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, uuid.New(), domain.StatusRejected)
		evt.SaleStartAt = time.Now().UTC().Add(5 * time.Minute)
		uc := app.NewModeratorActionUseCase(repo, nil, nil)
		if _, err := uc.Approve(ctx, app.ModeratorApproveInput{EventID: evt.ID, ModeratorID: modID}); !errors.Is(err, domain.ErrSaleStartTimeTooEarly) {
			t.Fatalf("err = %v", err)
		}
		if evt.Status != domain.StatusRejected {
			t.Fatalf("status = %s", evt.Status)
		}
	})
	t.Run("Approve loi luu DB", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, uuid.New(), domain.StatusPendingReview)
		repo.updateErr = errBoom
		uc := app.NewModeratorActionUseCase(repo, nil, nil)
		if _, err := uc.Approve(ctx, app.ModeratorApproveInput{EventID: evt.ID, ModeratorID: modID}); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("Approve khong co moderation/audit repo van thanh cong", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, uuid.New(), domain.StatusPendingReview)
		uc := app.NewModeratorActionUseCase(repo, nil, nil)
		got, err := uc.Approve(ctx, app.ModeratorApproveInput{EventID: evt.ID, ModeratorID: modID})
		if err != nil || got.Status != domain.StatusScheduled {
			t.Fatalf("got %v err %v", got, err)
		}
	})
	t.Run("Approve ghi audit ten moderator va ghi chu", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, uuid.New(), domain.StatusPendingReview)
		audit := newFakeAuditRepo()
		uc := app.NewModeratorActionUseCase(repo, newFakeModerationRepo(), audit)
		if _, err := uc.Approve(ctx, app.ModeratorApproveInput{EventID: evt.ID, ModeratorID: modID, Note: "ok"}); err != nil {
			t.Fatal(err)
		}
		l := audit.logs[0]
		if l.Action != "event.moderator_approved" || l.ActorType != "human" || l.ActorID == nil || *l.ActorID != modID.String() || l.Reason == nil || *l.Reason != "ok" {
			t.Fatalf("audit sai: %+v", l)
		}
	})

	t.Run("Reject su kien khong ton tai", func(t *testing.T) {
		uc := app.NewModeratorActionUseCase(newFakeRepo(), nil, nil)
		if _, err := uc.Reject(ctx, app.ModeratorRejectInput{EventID: uuid.New(), ModeratorID: modID, Reason: "vi pham"}); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("Reject sai trang thai", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, uuid.New(), domain.StatusOnSale)
		uc := app.NewModeratorActionUseCase(repo, nil, nil)
		if _, err := uc.Reject(ctx, app.ModeratorRejectInput{EventID: evt.ID, ModeratorID: modID, Reason: "vi pham"}); !errors.Is(err, domain.ErrInvalidStateTransition) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("Reject loi luu DB", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, uuid.New(), domain.StatusPendingReview)
		repo.updateErr = errBoom
		uc := app.NewModeratorActionUseCase(repo, nil, nil)
		if _, err := uc.Reject(ctx, app.ModeratorRejectInput{EventID: evt.ID, ModeratorID: modID, Reason: "vi pham"}); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("Reject cat khoang trang cua ly do khi ghi audit", func(t *testing.T) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, uuid.New(), domain.StatusPendingReview)
		audit := newFakeAuditRepo()
		uc := app.NewModeratorActionUseCase(repo, nil, audit)
		if _, err := uc.Reject(ctx, app.ModeratorRejectInput{EventID: evt.ID, ModeratorID: modID, Reason: "  noi dung cam  "}); err != nil {
			t.Fatal(err)
		}
		if r := audit.logs[0].Reason; r == nil || *r != "noi dung cam" || audit.logs[0].Action != "event.moderator_rejected" {
			t.Fatalf("audit sai: %+v", audit.logs[0])
		}
	})
}

func TestListModerationQueue_BienGioi(t *testing.T) {
	ctx := context.Background()

	t.Run("khong cau hinh moderation repo tra danh sach rong", func(t *testing.T) {
		items, err := app.NewListModerationQueueUseCase(newFakeRepo(), nil).Execute(ctx)
		if err != nil || items == nil || len(items) != 0 {
			t.Fatalf("items=%v err=%v", items, err)
		}
	})
	t.Run("loi doc hang cho duoc tra ve", func(t *testing.T) {
		mod := &queueFailModRepo{fakeModerationRepo: newFakeModerationRepo(), listErr: errBoom}
		if _, err := app.NewListModerationQueueUseCase(newFakeRepo(), mod).Execute(ctx); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("review cua su kien da mat bi bo qua, khong lam hong ca hang cho", func(t *testing.T) {
		repo := newFakeRepo()
		mod := newFakeModerationRepo()
		evt := createPendingEvent(t, repo)
		_ = mod.Create(ctx, &domain.ModerationReview{ID: uuid.New(), EventID: evt.ID, AiVerdict: domain.VerdictNeedsHuman})
		_ = mod.Create(ctx, &domain.ModerationReview{ID: uuid.New(), EventID: uuid.New(), AiVerdict: domain.VerdictNeedsHuman}) // mo coi
		items, err := app.NewListModerationQueueUseCase(repo, mod).Execute(ctx)
		if err != nil || len(items) != 1 || items[0].EventID != evt.ID {
			t.Fatalf("items=%v err=%v", items, err)
		}
	})
}

// ---------- Prewarm ----------

func TestGetPrewarmSchedule_NowRongVaLoiRepo(t *testing.T) {
	t.Run("Now rong thi dung gio hien tai (UTC)", func(t *testing.T) {
		before := time.Now().UTC()
		plan, err := app.NewGetPrewarmScheduleUseCase(&fakePrewarmRepo{}).Execute(context.Background(), app.GetPrewarmScheduleInput{Hold: -1})
		if err != nil {
			t.Fatal(err)
		}
		if plan.GeneratedAt.Before(before.Add(-time.Second)) || plan.GeneratedAt.After(time.Now().UTC().Add(time.Second)) {
			t.Fatalf("GeneratedAt = %v, khong gan gio hien tai", plan.GeneratedAt)
		}
		if plan.LeadSeconds != int64(domain.DefaultPrewarmLead.Seconds()) || plan.HoldSeconds != int64(domain.DefaultPrewarmHold.Seconds()) {
			t.Fatalf("lead/hold mac dinh sai: %d/%d", plan.LeadSeconds, plan.HoldSeconds)
		}
	})
	t.Run("khong cau hinh repo tra ke hoach rong", func(t *testing.T) {
		plan, err := app.NewGetPrewarmScheduleUseCase(nil).Execute(context.Background(), app.GetPrewarmScheduleInput{Now: time.Now()})
		if err != nil || plan.PrewarmActive || len(plan.ActiveEvents) != 0 {
			t.Fatalf("plan=%+v err=%v", plan, err)
		}
	})
}

// ---------- Sale report ----------

func TestSaleReport_BienGioiVaLoi(t *testing.T) {
	ctx := context.Background()
	owner := uuid.New()

	setup := func(t *testing.T) (app.SaleReportUseCase, *fakeEventRepo, *fakeReportRepo, *fakeAuditRepo, *domain.Event) {
		repo := newFakeRepo()
		evt := seedEvent(t, repo, owner, domain.StatusClosed)
		rr := newFakeReportRepo()
		au := newFakeAuditRepo()
		return app.NewSaleReportUseCase(repo, rr, au), repo, rr, au, evt
	}

	t.Run("ComputeMetrics uy quyen cho report repo", func(t *testing.T) {
		uc, _, rr, _, evt := setup(t)
		rr.metrics = &domain.PostSaleMetrics{EventID: evt.ID, Title: "Tong ket"}
		m, err := uc.ComputeMetrics(ctx, evt.ID)
		if err != nil || m.Title != "Tong ket" {
			t.Fatalf("m=%+v err=%v", m, err)
		}
		rr.err = errBoom
		if _, err := uc.ComputeMetrics(ctx, evt.ID); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("ComputeMetrics khong co report repo", func(t *testing.T) {
		uc := app.NewSaleReportUseCase(newFakeRepo(), nil, nil)
		if _, err := uc.ComputeMetrics(ctx, uuid.New()); err == nil {
			t.Fatal("phai bao loi khi chua cau hinh report repo")
		}
	})
	t.Run("SaveReport su kien khong ton tai", func(t *testing.T) {
		uc, _, rr, _, _ := setup(t)
		if _, err := uc.SaveReport(ctx, app.SaveSaleReportInput{EventID: uuid.New()}); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
		if len(rr.reports) != 0 {
			t.Fatal("khong duoc luu bao cao cho su kien khong ton tai")
		}
	})
	t.Run("SaveReport dat mac dinh metrics, gio va cat khoang trang", func(t *testing.T) {
		uc, _, rr, au, evt := setup(t)
		before := time.Now().UTC()
		rep, err := uc.SaveReport(ctx, app.SaveSaleReportInput{EventID: evt.ID, Narrative: "  noi dung \n", Model: " gemini "})
		if err != nil {
			t.Fatal(err)
		}
		if string(rep.Metrics) != "{}" || !json.Valid(rep.Metrics) {
			t.Fatalf("metrics mac dinh = %s", rep.Metrics)
		}
		if rep.Narrative != "noi dung" || rep.Model != "gemini" {
			t.Fatalf("narrative=%q model=%q", rep.Narrative, rep.Model)
		}
		if rep.GeneratedAt.Before(before) || rep.GeneratedAt.Location() != time.UTC {
			t.Fatalf("GeneratedAt = %v", rep.GeneratedAt)
		}
		if rr.reports[evt.ID] != rep {
			t.Fatal("bao cao chua luu")
		}
		if len(au.logs) != 1 || au.logs[0].Action != "event.sale_report_generated" || !strings.Contains(*au.logs[0].Reason, "model=gemini") {
			t.Fatalf("audit = %+v", au.logs)
		}
	})
	t.Run("SaveReport giu GeneratedAt cua ai-worker (doi sang UTC)", func(t *testing.T) {
		uc, _, _, _, evt := setup(t)
		at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))
		rep, err := uc.SaveReport(ctx, app.SaveSaleReportInput{EventID: evt.ID, GeneratedAt: at})
		if err != nil || !rep.GeneratedAt.Equal(at) || rep.GeneratedAt.Location() != time.UTC {
			t.Fatalf("rep=%+v err=%v", rep, err)
		}
	})
	t.Run("SaveReport loi luu duoc tra ve va khong ghi audit", func(t *testing.T) {
		uc, _, rr, au, evt := setup(t)
		rr.err = errBoom
		if _, err := uc.SaveReport(ctx, app.SaveSaleReportInput{EventID: evt.ID}); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
		if len(au.logs) != 0 {
			t.Fatal("khong duoc ghi audit khi luu that bai")
		}
	})
	t.Run("GetReport su kien khong ton tai", func(t *testing.T) {
		uc, _, _, _, _ := setup(t)
		if _, err := uc.GetReport(ctx, uuid.New(), owner, "ops"); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("RequestReport su kien khong ton tai", func(t *testing.T) {
		uc, _, _, _, _ := setup(t)
		if _, err := uc.RequestReport(ctx, uuid.New(), owner, "ops"); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("RequestReport loi outbox", func(t *testing.T) {
		uc, repo, _, _, evt := setup(t)
		repo.updateErr = errBoom
		if _, err := uc.RequestReport(ctx, evt.ID, owner, "organizer"); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
		if len(repo.outbox) != 0 {
			t.Fatal("giao dich loi thi khong co outbox")
		}
	})
	t.Run("RequestReport ghi nguoi yeu cau vao payload", func(t *testing.T) {
		uc, repo, _, _, evt := setup(t)
		if _, err := uc.RequestReport(ctx, evt.ID, owner, "organizer"); err != nil {
			t.Fatal(err)
		}
		p := repo.outbox[0].Payload.(map[string]any)
		if p["requested_by"] != "organizer:"+owner.String() || p["event_id"] != evt.ID.String() {
			t.Fatalf("payload = %+v", p)
		}
	})
}

// ---------- Upload anh ----------

type errStorage struct {
	stubStorage
	putErr, presignErr error
}

func (s *errStorage) PutObject(ctx context.Context, key, ct string, data []byte) (string, error) {
	if s.putErr != nil {
		return "", s.putErr
	}
	return s.stubStorage.PutObject(ctx, key, ct, data)
}

func (s *errStorage) PresignUpload(ctx context.Context, key, ct string, max int64) (domain.PresignedUpload, error) {
	if s.presignErr != nil {
		return domain.PresignedUpload{}, s.presignErr
	}
	return s.stubStorage.PresignUpload(ctx, key, ct, max)
}

type fnResizer func() (map[domain.VariantName][]byte, error)

func (f fnResizer) ResizeVariants([]byte, string) (map[domain.VariantName][]byte, error) { return f() }

var _ port.ImageResizer = fnResizer(nil)

func TestUploadEventImage_LoiVaDinhDang(t *testing.T) {
	ctx := context.Background()
	org := uuid.New()
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x01}
	jpg := []byte{0xFF, 0xD8, 0xFF, 0xE0}

	setup := func(t *testing.T) (*fakeEventRepo, *domain.Event) {
		repo := newFakeRepo()
		return repo, seedEvent(t, repo, org, domain.StatusDraft)
	}
	okResize := func() (map[domain.VariantName][]byte, error) {
		return stubResizer{}.ResizeVariants(nil, "")
	}

	t.Run("su kien khong ton tai", func(t *testing.T) {
		uc := app.NewUploadEventImageUseCase(newFakeRepo(), &stubStorage{stored: map[string][]byte{}}, fnResizer(okResize))
		if _, err := uc.Upload(ctx, uuid.New(), org, png); !errors.Is(err, domain.ErrEventNotFound) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("du lieu khong hop le", func(t *testing.T) {
		repo, evt := setup(t)
		st := &stubStorage{stored: map[string][]byte{}}
		uc := app.NewUploadEventImageUseCase(repo, st, fnResizer(okResize))
		if _, err := uc.Upload(ctx, evt.ID, org, nil); !errors.Is(err, domain.ErrEmptyMedia) {
			t.Fatalf("rong: %v", err)
		}
		if _, err := uc.Upload(ctx, evt.ID, org, []byte("GIF89a-khong-ho-tro")); !errors.Is(err, domain.ErrUnsupportedMediaType) {
			t.Fatalf("gif: %v", err)
		}
		if len(st.stored) != 0 {
			t.Fatal("khong duoc luu gi khi du lieu khong hop le")
		}
	})
	t.Run("resize loi", func(t *testing.T) {
		repo, evt := setup(t)
		st := &stubStorage{stored: map[string][]byte{}}
		uc := app.NewUploadEventImageUseCase(repo, st, fnResizer(func() (map[domain.VariantName][]byte, error) { return nil, errBoom }))
		if _, err := uc.Upload(ctx, evt.ID, org, png); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v", err)
		}
		if len(st.stored) != 0 {
			t.Fatal("khong duoc luu khi resize loi")
		}
	})
	t.Run("thieu bien the anh", func(t *testing.T) {
		repo, evt := setup(t)
		st := &stubStorage{stored: map[string][]byte{}}
		uc := app.NewUploadEventImageUseCase(repo, st, fnResizer(func() (map[domain.VariantName][]byte, error) {
			return map[domain.VariantName][]byte{domain.VariantThumb: {1}, domain.VariantCard: {}, domain.VariantBanner: {3}}, nil
		}))
		if _, err := uc.Upload(ctx, evt.ID, org, png); err == nil || !strings.Contains(err.Error(), string(domain.VariantCard)) {
			t.Fatalf("muon loi nhac bien the card, nhan %v", err)
		}
	})
	t.Run("loi luu storage duoc boc kem ten bien the", func(t *testing.T) {
		repo, evt := setup(t)
		st := &errStorage{stubStorage: stubStorage{stored: map[string][]byte{}}, putErr: errBoom}
		uc := app.NewUploadEventImageUseCase(repo, st, fnResizer(okResize))
		_, err := uc.Upload(ctx, evt.ID, org, png)
		if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), string(domain.VariantThumb)) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("JPEG dung duoi jpg va key theo su kien", func(t *testing.T) {
		repo, evt := setup(t)
		st := &stubStorage{stored: map[string][]byte{}}
		uc := app.NewUploadEventImageUseCase(repo, st, fnResizer(okResize))
		res, err := uc.Upload(ctx, evt.ID, org, jpg)
		if err != nil {
			t.Fatal(err)
		}
		if res.MIMEType != "image/jpeg" || res.EventID != evt.ID.String() {
			t.Fatalf("res = %+v", res)
		}
		for _, v := range []domain.VariantName{domain.VariantThumb, domain.VariantCard, domain.VariantBanner} {
			if !strings.HasSuffix(res.Variants[v], "events/"+evt.ID.String()+"/"+string(v)+".jpg") {
				t.Fatalf("url %s = %q", v, res.Variants[v])
			}
		}
	})
}

func TestPresignEventImage_LoiVaDuoiFile(t *testing.T) {
	ctx := context.Background()
	org := uuid.New()
	repo := newFakeRepo()
	evt := seedEvent(t, repo, org, domain.StatusDraft)
	st := &errStorage{stubStorage: stubStorage{stored: map[string][]byte{}}}
	uc := app.NewPresignEventImageUseCase(repo, st)

	if _, err := uc.Execute(ctx, uuid.New(), org, "image/png", 10); !errors.Is(err, domain.ErrEventNotFound) {
		t.Fatalf("khong ton tai: %v", err)
	}
	if _, err := uc.Execute(ctx, evt.ID, uuid.New(), "image/png", 10); !errors.Is(err, domain.ErrMediaForbidden) {
		t.Fatalf("nguoi la: %v", err)
	}
	if _, err := uc.Execute(ctx, evt.ID, org, "image/png", domain.MaxEventImageBytes+1); !errors.Is(err, domain.ErrMediaTooLarge) {
		t.Fatalf("qua lon: %v", err)
	}
	if _, err := uc.Execute(ctx, evt.ID, org, "image/png", 0); !errors.Is(err, domain.ErrEmptyMedia) {
		t.Fatalf("rong: %v", err)
	}

	png, err := uc.Execute(ctx, evt.ID, org, "image/png", 100)
	if err != nil || png.ObjectKey != "events/"+evt.ID.String()+"/original.png" {
		t.Fatalf("png key = %q err %v", png.ObjectKey, err)
	}
	jpg, err := uc.Execute(ctx, evt.ID, org, "IMAGE/JPG", 100)
	if err != nil || jpg.ObjectKey != "events/"+evt.ID.String()+"/original.jpg" {
		t.Fatalf("jpg key = %q err %v", jpg.ObjectKey, err)
	}

	st.presignErr = errBoom
	if _, err := uc.Execute(ctx, evt.ID, org, "image/png", 100); !errors.Is(err, errBoom) {
		t.Fatalf("loi storage: %v", err)
	}
}
