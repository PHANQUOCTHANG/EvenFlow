//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/eventflow/eventflow/libs/go/testx"
	"github.com/eventflow/eventflow/services/event/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/eventflow/eventflow/services/event/internal/port"
)

func openExtraDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", testx.Postgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func closedExtraDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", testx.Postgres(t))
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	return db
}

func seedIdentityRow(t *testing.T, db *sql.DB, role string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := db.Exec(`INSERT INTO identities (id, email, password_hash, role) VALUES ($1, $2, 'x', $3)`,
		id, id.String()+"@extra.local", role); err != nil {
		t.Fatal(err)
	}
	return id
}

func newDraftEvent(t *testing.T, org uuid.UUID, saleStartIn time.Duration, saleEnd *time.Time) *domain.Event {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	e, err := domain.NewEvent(org, "x-"+uuid.NewString()[:8], "Extra Show", "mo ta", "San van dong",
		now.Add(saleStartIn+72*time.Hour), now.Add(saleStartIn), saleEnd)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func inventory(t *testing.T, db *sql.DB, tier uuid.UUID) (buckets, capacity, available int) {
	t.Helper()
	if err := db.QueryRow(`SELECT count(*), COALESCE(sum(capacity),0), COALESCE(sum(available),0) FROM ticket_inventory WHERE ticket_type_id=$1`, tier).
		Scan(&buckets, &capacity, &available); err != nil {
		t.Fatal(err)
	}
	return
}

func TestTichHop_EventRepo_TaoDocTheoIDVaSlug(t *testing.T) {
	ctx := context.Background()
	db := openExtraDB(t)
	repo := postgres.NewEventRepository(db)
	org := seedIdentityRow(t, db, "organizer")

	end := time.Now().UTC().Add(200 * time.Hour).Truncate(time.Microsecond)
	e := newDraftEvent(t, org, 24*time.Hour, &end)
	if err := repo.Create(ctx, e); err != nil {
		t.Fatal(err)
	}
	tier, _ := domain.NewTicketTier(e.ID, "VIP", 900000, 40)
	cheap, _ := domain.NewTicketTier(e.ID, "GA", 100000, 60)
	for _, tr := range []*domain.TicketTier{tier, cheap} {
		if err := repo.AddTier(ctx, tr); err != nil {
			t.Fatal(err)
		}
	}

	byID, err := repo.GetByID(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	bySlug, err := repo.GetBySlug(ctx, e.Slug)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range []*domain.Event{byID, bySlug} {
		if got.ID != e.ID || got.Title != "Extra Show" || got.Venue != "San van dong" || got.Description != "mo ta" ||
			got.Status != domain.StatusDraft || got.HoldTTLSeconds != 600 || got.MaxPerOrder != 4 {
			t.Fatalf("su kien doc ve sai: %+v", got)
		}
		if got.SaleEndAt == nil || !got.SaleEndAt.Equal(end) {
			t.Fatalf("sale_end_at = %v, muon %v", got.SaleEndAt, end)
		}
		if len(got.Tiers) != 2 || got.Tiers[0].Name != "GA" || got.Tiers[1].Name != "VIP" {
			t.Fatalf("tiers phai xep theo gia tang dan: %+v", got.Tiers)
		}
	}

	if _, err := repo.GetByID(ctx, uuid.New()); !errors.Is(err, domain.ErrEventNotFound) {
		t.Fatalf("GetByID khong co: %v", err)
	}
	if _, err := repo.GetBySlug(ctx, "khong-ton-tai-"+uuid.NewString()); !errors.Is(err, domain.ErrEventNotFound) {
		t.Fatalf("GetBySlug khong co: %v", err)
	}

	// Su kien khong co sale_end_at/mo ta/dia diem: cac cot NULL phai ve gia tri rong.
	bare := newDraftEvent(t, org, 24*time.Hour, nil)
	bare.Description, bare.Venue = "", ""
	if err := repo.Create(ctx, bare); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE events SET description=NULL, venue=NULL WHERE id=$1`, bare.ID); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetByID(ctx, bare.ID)
	if err != nil || got.SaleEndAt != nil || got.Description != "" || got.Venue != "" || len(got.Tiers) != 0 {
		t.Fatalf("su kien NULL: %+v %v", got, err)
	}
}

func TestTichHop_EventRepo_TrungSlugVaListByOrganizer(t *testing.T) {
	ctx := context.Background()
	db := openExtraDB(t)
	repo := postgres.NewEventRepository(db)
	org := seedIdentityRow(t, db, "organizer")
	other := seedIdentityRow(t, db, "organizer")

	first := newDraftEvent(t, org, 24*time.Hour, nil)
	if err := repo.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	dup := newDraftEvent(t, org, 24*time.Hour, nil)
	dup.Slug = first.Slug
	if err := repo.Create(ctx, dup); err == nil {
		t.Fatal("trung slug phai bi tu choi")
	}

	time.Sleep(5 * time.Millisecond)
	second := newDraftEvent(t, org, 48*time.Hour, nil)
	second.CreatedAt = first.CreatedAt.Add(time.Second)
	if err := repo.Create(ctx, second); err != nil {
		t.Fatal(err)
	}
	foreign := newDraftEvent(t, other, 24*time.Hour, nil)
	if err := repo.Create(ctx, foreign); err != nil {
		t.Fatal(err)
	}

	list, err := repo.ListByOrganizer(ctx, org)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("ListByOrganizer phai tra su kien cua minh, moi nhat truoc: %+v", list)
	}
	if empty, err := repo.ListByOrganizer(ctx, uuid.New()); err != nil || len(empty) != 0 {
		t.Fatalf("organizer la: %v %v", empty, err)
	}
}

func TestTichHop_EventRepo_UpdateVaUpdateWithOutboxThanhCong(t *testing.T) {
	ctx := context.Background()
	db := openExtraDB(t)
	repo := postgres.NewEventRepository(db)
	org := seedIdentityRow(t, db, "organizer")
	e := newDraftEvent(t, org, 24*time.Hour, nil)
	if err := repo.Create(ctx, e); err != nil {
		t.Fatal(err)
	}

	e.Title, e.Venue = "Ten Moi", "Dia diem Moi"
	e.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if err := repo.Update(ctx, e); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.GetByID(ctx, e.ID)
	if got.Title != "Ten Moi" || got.Venue != "Dia diem Moi" {
		t.Fatalf("Update chua ghi: %+v", got)
	}

	e.Status = domain.StatusPendingReview
	msg := portMsg(e.ID, map[string]any{"event_id": e.ID.String()})
	if err := repo.UpdateWithOutbox(ctx, e, msg); err != nil {
		t.Fatal(err)
	}
	var status string
	var n int
	_ = db.QueryRow(`SELECT status FROM events WHERE id=$1`, e.ID).Scan(&status)
	_ = db.QueryRow(`SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND routing_key='moderation'`, e.ID).Scan(&n)
	if status != "PENDING_REVIEW" || n != 1 {
		t.Fatalf("status=%s outbox=%d, muon PENDING_REVIEW va 1", status, n)
	}
}

func TestTichHop_EventRepo_UpdateTier_TangGiamQuotaGiuTongKho(t *testing.T) {
	ctx := context.Background()
	db := openExtraDB(t)
	repo := postgres.NewEventRepository(db)
	org := seedIdentityRow(t, db, "organizer")
	e := newDraftEvent(t, org, 24*time.Hour, nil)
	if err := repo.Create(ctx, e); err != nil {
		t.Fatal(err)
	}
	tier, _ := domain.NewTicketTier(e.ID, "GA", 100000, 100)
	if err := repo.AddTier(ctx, tier); err != nil {
		t.Fatal(err)
	}
	if b, c, a := inventory(t, db, tier.ID); b != 32 || c != 100 || a != 100 {
		t.Fatalf("kho ban dau: %d bucket, cap %d, avail %d", b, c, a)
	}
	// AddTier lap lai khong nhan doi kho (ON CONFLICT DO NOTHING) nhung trung id ticket_types -> loi.
	if err := repo.AddTier(ctx, tier); err == nil {
		t.Fatal("them lai cung tier phai loi")
	}
	if _, c, _ := inventory(t, db, tier.ID); c != 100 {
		t.Fatalf("kho bi doi sau AddTier loi: %d", c)
	}

	// Ban 30 ve o bucket 0 de chung minh tang quota khong dung vao phan da ban.
	if _, err := db.Exec(`UPDATE ticket_inventory SET available = available - 3 WHERE ticket_type_id=$1 AND bucket=0`, tier.ID); err != nil {
		t.Fatal(err)
	}

	up := *tier
	up.Name, up.PriceCents, up.Quota = "GA+", 120000, 164
	if err := repo.UpdateTier(ctx, &up); err != nil {
		t.Fatal(err)
	}
	if _, c, a := inventory(t, db, tier.ID); c != 164 || a != 161 {
		t.Fatalf("sau khi tang quota: cap %d avail %d, muon 164/161", c, a)
	}
	tiers, err := repo.GetTiersByEventID(ctx, e.ID)
	if err != nil || len(tiers) != 1 || tiers[0].Name != "GA+" || tiers[0].PriceCents != 120000 || tiers[0].Quota != 164 {
		t.Fatalf("tier sau cap nhat: %+v %v", tiers, err)
	}

	down := up
	down.Quota = 64
	if err := repo.UpdateTier(ctx, &down); err != nil {
		t.Fatal(err)
	}
	if _, c, a := inventory(t, db, tier.ID); c != 64 || a != 64 {
		t.Fatalf("sau khi giam quota: cap %d avail %d, muon 64/64", c, a)
	}

	same := down
	same.Name = "GA same"
	if err := repo.UpdateTier(ctx, &same); err != nil {
		t.Fatal(err)
	}
	if _, c, _ := inventory(t, db, tier.ID); c != 64 {
		t.Fatalf("quota khong doi nhung kho doi: %d", c)
	}

	ghost := *tier
	ghost.ID = uuid.New()
	if err := repo.UpdateTier(ctx, &ghost); err == nil {
		t.Fatal("tier khong ton tai phai loi")
	}
}

func TestTichHop_EventRepo_DBDongTraLoiMoiThaoTac(t *testing.T) {
	ctx := context.Background()
	repo := postgres.NewEventRepository(closedExtraDB(t))
	e := newDraftEvent(t, uuid.New(), time.Hour, nil)
	tier, _ := domain.NewTicketTier(e.ID, "GA", 1, 10)

	checks := map[string]error{
		"Create":           repo.Create(ctx, e),
		"Update":           repo.Update(ctx, e),
		"UpdateWithOutbox": repo.UpdateWithOutbox(ctx, e, portMsg(e.ID, 1)),
		"AddTier":          repo.AddTier(ctx, tier),
		"UpdateTier":       repo.UpdateTier(ctx, tier),
	}
	_, checks["GetByID"] = repo.GetByID(ctx, e.ID)
	_, checks["GetBySlug"] = repo.GetBySlug(ctx, e.Slug)
	_, checks["ListPublic"] = repo.ListPublic(ctx, 5)
	_, checks["ListByOrganizer"] = repo.ListByOrganizer(ctx, e.OrganizerID)
	_, checks["GetTiersByEventID"] = repo.GetTiersByEventID(ctx, e.ID)
	for name, err := range checks {
		if err == nil {
			t.Errorf("%s: DB dong phai tra loi", name)
		}
		if errors.Is(err, domain.ErrEventNotFound) {
			t.Errorf("%s: loi ha tang bi nuot thanh not found", name)
		}
	}
}

func TestTichHop_ModerationRepo_VongDoiDanhGia(t *testing.T) {
	ctx := context.Background()
	db := openExtraDB(t)
	evRepo := postgres.NewEventRepository(db)
	repo := postgres.NewModerationRepository(db)
	org := seedIdentityRow(t, db, "organizer")
	mod := seedIdentityRow(t, db, "moderator")
	e := newDraftEvent(t, org, 24*time.Hour, nil)
	if err := evRepo.Create(ctx, e); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.GetLatestByEventID(ctx, e.ID); !errors.Is(err, domain.ErrModReviewNotFound) {
		t.Fatalf("chua co review: %v", err)
	}

	t0 := time.Now().UTC().Truncate(time.Microsecond)
	older := &domain.ModerationReview{ID: uuid.New(), EventID: e.ID, AiScore: 0.9, AiVerdict: domain.AiVerdict("AUTO_APPROVED"),
		AiReasons: []string{"ok"}, CreatedAt: t0.Add(-time.Hour)}
	needs := &domain.ModerationReview{ID: uuid.New(), EventID: e.ID, AiScore: 0.55, AiVerdict: domain.AiVerdict("NEEDS_HUMAN"),
		AiReasons: []string{"mo ho", "can nguoi xem"}, CreatedAt: t0}
	for _, r := range []*domain.ModerationReview{older, needs} {
		if err := repo.Create(ctx, r); err != nil {
			t.Fatal(err)
		}
	}

	got, err := repo.GetLatestByEventID(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != needs.ID || got.AiScore != 0.55 || got.AiVerdict != "NEEDS_HUMAN" || len(got.AiReasons) != 2 ||
		got.HumanID != nil || got.HumanVerdict != nil || got.HumanNote != nil || got.DecidedAt != nil {
		t.Fatalf("review moi nhat sai: %+v", got)
	}

	pending, err := repo.ListNeedsHuman(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range pending {
		if p.ID == older.ID {
			t.Fatal("AUTO_APPROVED khong duoc nam trong hang cho nguoi duyet")
		}
		if p.ID == needs.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("review NEEDS_HUMAN chua quyet phai co trong hang cho")
	}

	decided := t0.Add(time.Minute)
	if err := repo.SetHumanDecision(ctx, needs.ID, mod, "APPROVED", "du dieu kien", decided); err != nil {
		t.Fatal(err)
	}
	got, _ = repo.GetLatestByEventID(ctx, e.ID)
	if got.HumanID == nil || *got.HumanID != mod || got.HumanVerdict == nil || *got.HumanVerdict != "APPROVED" ||
		got.HumanNote == nil || *got.HumanNote != "du dieu kien" || got.DecidedAt == nil || !got.DecidedAt.Equal(decided) {
		t.Fatalf("quyet dinh nguoi chua ghi dung: %+v", got)
	}
	pending, _ = repo.ListNeedsHuman(ctx)
	for _, p := range pending {
		if p.ID == needs.ID {
			t.Fatal("review da quyet khong duoc con trong hang cho")
		}
	}

	if err := repo.SetHumanDecision(ctx, uuid.New(), mod, "APPROVED", "", decided); !errors.Is(err, domain.ErrModReviewNotFound) {
		t.Fatalf("review la: %v", err)
	}
}

func TestTichHop_ModerationRepo_DBDongVaDuLieuNull(t *testing.T) {
	ctx := context.Background()
	db := openExtraDB(t)
	evRepo := postgres.NewEventRepository(db)
	repo := postgres.NewModerationRepository(db)
	org := seedIdentityRow(t, db, "organizer")
	e := newDraftEvent(t, org, 24*time.Hour, nil)
	if err := evRepo.Create(ctx, e); err != nil {
		t.Fatal(err)
	}
	// Dong chi co event_id: ai_* NULL phai doc ve gia tri khong, khong loi Scan.
	id := uuid.New()
	if _, err := db.Exec(`INSERT INTO moderation_reviews (id, event_id) VALUES ($1,$2)`, id, e.ID); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetLatestByEventID(ctx, e.ID)
	if err != nil || got.ID != id || got.AiScore != 0 || got.AiVerdict != "" || got.AiReasons != nil {
		t.Fatalf("dong NULL: %+v %v", got, err)
	}

	closed := postgres.NewModerationRepository(closedExtraDB(t))
	if err := closed.Create(ctx, &domain.ModerationReview{ID: uuid.New(), EventID: e.ID}); err == nil {
		t.Error("Create phai loi")
	}
	if _, err := closed.GetLatestByEventID(ctx, e.ID); err == nil || errors.Is(err, domain.ErrModReviewNotFound) {
		t.Errorf("GetLatestByEventID: %v", err)
	}
	if _, err := closed.ListNeedsHuman(ctx); err == nil {
		t.Error("ListNeedsHuman phai loi")
	}
	if err := closed.SetHumanDecision(ctx, id, uuid.New(), "APPROVED", "", time.Now()); err == nil || errors.Is(err, domain.ErrModReviewNotFound) {
		t.Errorf("SetHumanDecision: %v", err)
	}
}

func TestTichHop_AuditRepo_GhiVaLietKeTheoChuDe(t *testing.T) {
	ctx := context.Background()
	db := openExtraDB(t)
	repo := postgres.NewAuditLogRepository(db)
	subject := "event:" + uuid.NewString()
	actor, reason := "ai-moderator", "diem thap"
	t0 := time.Now().UTC().Truncate(time.Microsecond)

	older := &domain.AuditLog{ActorType: "ai", ActorID: &actor, Action: "MODERATION_SCORED", Subject: subject, Reason: &reason,
		Metadata: map[string]any{"score": 0.4}, CreatedAt: t0.Add(-time.Minute)}
	newer := &domain.AuditLog{ActorType: "system", Action: "EVENT_REJECTED", Subject: subject, CreatedAt: t0}
	for _, l := range []*domain.AuditLog{older, newer} {
		if err := repo.Create(ctx, l); err != nil || l.ID == 0 {
			t.Fatalf("Create: id=%d %v", l.ID, err)
		}
	}
	if err := repo.Create(ctx, &domain.AuditLog{ActorType: "system", Action: "X", Subject: subject, Metadata: make(chan int), CreatedAt: t0}); err == nil {
		t.Fatal("metadata khong marshal duoc phai loi")
	}

	logs, err := repo.ListBySubject(ctx, subject)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 2 || logs[0].ID != newer.ID || logs[1].ID != older.ID {
		t.Fatalf("phai tra moi nhat truoc: %+v", logs)
	}
	if logs[0].ActorID != nil || logs[0].Reason != nil || logs[0].Metadata != nil {
		t.Fatalf("cot NULL phai la nil: %+v", logs[0])
	}
	if logs[1].ActorID == nil || *logs[1].ActorID != "ai-moderator" || *logs[1].Reason != "diem thap" {
		t.Fatalf("actor/reason: %+v", logs[1])
	}
	raw, _ := json.Marshal(logs[1].Metadata)
	if string(raw) != `{"score":0.4}` {
		t.Fatalf("metadata = %s", raw)
	}
	if none, err := repo.ListBySubject(ctx, "event:khong-co"); err != nil || len(none) != 0 {
		t.Fatalf("chu de la: %v %v", none, err)
	}

	closed := postgres.NewAuditLogRepository(closedExtraDB(t))
	if err := closed.Create(ctx, newer); err == nil {
		t.Error("Create phai loi khi DB dong")
	}
	if _, err := closed.ListBySubject(ctx, subject); err == nil {
		t.Error("ListBySubject phai loi khi DB dong")
	}
}

func TestTichHop_PrewarmVaSaleSchedule_LoiVaReceiverNil(t *testing.T) {
	ctx := context.Background()
	var nilRepo *postgres.PrewarmRepository
	if got, err := nilRepo.ListPrewarmCandidates(ctx, time.Now()); got != nil || err != nil {
		t.Fatalf("repo nil phai tra nil,nil: %v %v", got, err)
	}
	if got, err := postgres.NewPrewarmRepository(nil).ListPrewarmCandidates(ctx, time.Now()); got != nil || err != nil {
		t.Fatalf("db nil phai tra nil,nil: %v %v", got, err)
	}
	closed := closedExtraDB(t)
	if _, err := postgres.NewPrewarmRepository(closed).ListPrewarmCandidates(ctx, time.Now()); err == nil {
		t.Error("prewarm: DB dong phai loi")
	}
	if _, err := postgres.NewSaleScheduleRepository(closed).OpenDueSales(ctx, time.Now()); err == nil {
		t.Error("OpenDueSales: DB dong phai loi")
	}
}

func TestTichHop_PrewarmRepo_UngVienVaTongQuota(t *testing.T) {
	ctx := context.Background()
	db := openExtraDB(t)
	evRepo := postgres.NewEventRepository(db)
	org := seedIdentityRow(t, db, "organizer")
	now := time.Now().UTC()

	mk := func(status domain.EventStatus, saleStartIn time.Duration, quotas ...int) *domain.Event {
		e := newDraftEvent(t, org, saleStartIn, nil)
		if err := evRepo.Create(ctx, e); err != nil {
			t.Fatal(err)
		}
		e.Status = status
		if err := evRepo.Update(ctx, e); err != nil {
			t.Fatal(err)
		}
		for i, q := range quotas {
			tr, _ := domain.NewTicketTier(e.ID, "T"+string(rune('A'+i)), 1000, q)
			if err := evRepo.AddTier(ctx, tr); err != nil {
				t.Fatal(err)
			}
		}
		return e
	}
	sched := mk(domain.StatusScheduled, 2*time.Hour, 100, 50)
	oldOnSale := mk(domain.StatusOnSale, -48*time.Hour, 10)
	recentOnSale := mk(domain.StatusOnSale, -time.Minute, 7)
	draft := mk(domain.StatusDraft, time.Hour, 5)

	cands, err := postgres.NewPrewarmRepository(db).ListPrewarmCandidates(ctx, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	byID := map[uuid.UUID]domain.PrewarmEventCandidate{}
	for _, c := range cands {
		byID[c.ID] = c
	}
	if c, ok := byID[sched.ID]; !ok || c.TotalQuota != 150 || c.Status != domain.StatusScheduled || c.Title != "Extra Show" {
		t.Fatalf("SCHEDULED phai co tong quota 150: %+v %v", c, ok)
	}
	if c, ok := byID[recentOnSale.ID]; !ok || c.TotalQuota != 7 {
		t.Fatalf("ON_SALE vua mo phai co: %+v %v", c, ok)
	}
	if _, ok := byID[oldOnSale.ID]; ok {
		t.Fatal("ON_SALE mo tu truoc moc khong duoc co")
	}
	if _, ok := byID[draft.ID]; ok {
		t.Fatal("DRAFT khong duoc co")
	}
	for i := 1; i < len(cands); i++ {
		if cands[i].SaleStartAt.Before(cands[i-1].SaleStartAt) {
			t.Fatal("phai sap theo sale_start_at tang dan")
		}
	}
}

func TestTichHop_ReportRepo_KhongCoDuLieuVaDBDong(t *testing.T) {
	ctx := context.Background()
	db := openExtraDB(t)
	repo := postgres.NewReportRepository(db)

	if _, err := repo.ComputePostSaleMetrics(ctx, uuid.New()); !errors.Is(err, domain.ErrEventNotFound) {
		t.Fatalf("su kien la: %v", err)
	}
	if _, err := repo.GetLatestReportByEventID(ctx, uuid.New()); !errors.Is(err, domain.ErrSaleReportNotFound) {
		t.Fatalf("chua co bao cao: %v", err)
	}

	org := seedIdentityRow(t, db, "organizer")
	e := newDraftEvent(t, org, -time.Hour, nil)
	e.Status = domain.StatusClosed
	if err := postgres.NewEventRepository(db).Create(ctx, e); err != nil {
		t.Fatal(err)
	}
	// Su kien khong don/queue/bot: moi con so bang 0 va khong loi chia cho 0.
	m, err := repo.ComputePostSaleMetrics(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if m.Commerce.TicketsSold != 0 || m.Commerce.PaidOrders != 0 || m.Funnel.LobbyCount != 0 || m.Fraud.TotalEvaluated != 0 || len(m.Fraud.TopFiredRules) != 0 {
		t.Fatalf("metrics rong sai: %+v", m)
	}

	// Luu mat dinh: sinh ID va generated_at; ban moi nhat thang.
	first := &domain.SaleReport{EventID: e.ID, Metrics: json.RawMessage(`{"v":1}`), Narrative: "ban dau", Model: "m1", GeneratedAt: time.Now().UTC().Add(-time.Hour)}
	second := &domain.SaleReport{EventID: e.ID, Metrics: json.RawMessage(`{"v":2}`)}
	for _, r := range []*domain.SaleReport{first, second} {
		if err := repo.SaveReport(ctx, r); err != nil {
			t.Fatal(err)
		}
		if r.ID == uuid.Nil || r.GeneratedAt.IsZero() {
			t.Fatalf("SaveReport phai dien ID/GeneratedAt: %+v", r)
		}
	}
	got, err := repo.GetLatestReportByEventID(ctx, e.ID)
	if err != nil || got.ID != second.ID || got.Narrative != "" || got.Model != "" {
		t.Fatalf("bao cao moi nhat: %+v %v", got, err)
	}

	closed := postgres.NewReportRepository(closedExtraDB(t))
	if _, err := closed.ComputePostSaleMetrics(ctx, e.ID); err == nil || errors.Is(err, domain.ErrEventNotFound) {
		t.Errorf("Compute: %v", err)
	}
	if err := closed.SaveReport(ctx, second); err == nil {
		t.Error("SaveReport phai loi")
	}
	if _, err := closed.GetLatestReportByEventID(ctx, e.ID); err == nil || errors.Is(err, domain.ErrSaleReportNotFound) {
		t.Errorf("GetLatest: %v", err)
	}
}

func portMsg(aggregate uuid.UUID, payload any) port.OutboxMessage {
	return port.OutboxMessage{AggregateType: "event", AggregateID: aggregate, RoutingKey: "moderation", Payload: payload}
}
