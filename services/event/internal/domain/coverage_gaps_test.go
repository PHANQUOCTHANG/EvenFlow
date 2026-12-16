package domain_test

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
	"github.com/google/uuid"
)

func TestNewTicketTier_Validation(t *testing.T) {
	eid := uuid.New()
	tests := []struct {
		name    string
		tier    string
		price   int64
		quota   int
		wantErr error
		anyErr  bool
	}{
		{name: "hop le", tier: "  VIP  ", price: 0, quota: 10},
		{name: "ten rong", tier: "   ", price: 100, quota: 10, anyErr: true},
		{name: "gia am", tier: "VIP", price: -1, quota: 10, wantErr: domain.ErrInvalidPrice},
		{name: "quota 0", tier: "VIP", price: 100, quota: 0, wantErr: domain.ErrInvalidQuota},
		{name: "quota am", tier: "VIP", price: 100, quota: -5, wantErr: domain.ErrInvalidQuota},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.NewTicketTier(eid, tc.tier, tc.price, tc.quota)
			if tc.wantErr != nil || tc.anyErr {
				if err == nil || (tc.wantErr != nil && !errors.Is(err, tc.wantErr)) {
					t.Fatalf("err = %v, muon %v", err, tc.wantErr)
				}
				if got != nil {
					t.Fatal("khong duoc tra tier khi loi")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Name != "VIP" || got.EventID != eid || got.Quota != tc.quota || got.Currency != "VND" || got.BucketCount != 32 {
				t.Fatalf("tier sai: %+v", got)
			}
		})
	}
}

func TestDistributeAdditionalQuota_TongBangDeltaVaMacDinh32Bucket(t *testing.T) {
	tests := []struct {
		name        string
		bucketCount int
		delta       int
		wantSum     int
		wantLen     int
	}{
		{"delta duong chia du", 0, 100, 100, 32}, // BucketCount 0 -> mac dinh 32
		{"delta nho hon so bucket", 8, 3, 3, 8},
		{"delta khong", 8, 0, 0, 8},
		{"delta am bi bo qua", 8, -4, 0, 8},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tier := &domain.TicketTier{Quota: 1000, BucketCount: tc.bucketCount}
			got := tier.DistributeAdditionalQuota(tc.delta)
			sum := 0
			for _, v := range got {
				sum += v
			}
			if len(got) != tc.wantLen || sum != tc.wantSum {
				t.Fatalf("len=%d sum=%d, muon len=%d sum=%d", len(got), sum, tc.wantLen, tc.wantSum)
			}
		})
	}
}

func TestDistributeQuota_QuotaKhongHopLeTraBucketRong(t *testing.T) {
	tier := &domain.TicketTier{Quota: 0, BucketCount: 4}
	got := tier.DistributeQuota()
	if len(got) != 4 {
		t.Fatalf("len = %d", len(got))
	}
	for _, v := range got {
		if v != 0 {
			t.Fatalf("quota 0 thi moi bucket phai 0, nhan %v", got)
		}
	}
}

func TestEvent_UpdateDetails(t *testing.T) {
	newStart := time.Now().UTC().Add(72 * time.Hour)
	newSale := time.Now().UTC().Add(3 * time.Hour)

	t.Run("cap nhat khi DRAFT", func(t *testing.T) {
		evt := createValidBaseEvent(t)
		end := newStart.Add(2 * time.Hour)
		if err := evt.UpdateDetails("  Tieu de moi ", "mo ta", "san van dong", newStart, newSale, &end); err != nil {
			t.Fatal(err)
		}
		if evt.Title != "Tieu de moi" || evt.Description != "mo ta" || evt.Venue != "san van dong" {
			t.Fatalf("thong tin chua cap nhat: %+v", evt)
		}
		if !evt.StartsAt.Equal(newStart) || !evt.SaleStartAt.Equal(newSale) || evt.SaleEndAt == nil || !evt.SaleEndAt.Equal(end) {
			t.Fatalf("moc thoi gian chua cap nhat: %+v", evt)
		}
	})

	t.Run("REJECTED va SCHEDULED duoc sua", func(t *testing.T) {
		for _, st := range []domain.EventStatus{domain.StatusRejected, domain.StatusScheduled} {
			evt := createValidBaseEvent(t)
			evt.Status = st
			if err := evt.UpdateDetails("T", "", "", newStart, newSale, nil); err != nil {
				t.Fatalf("%s: %v", st, err)
			}
		}
	})

	t.Run("trang thai khong cho sua", func(t *testing.T) {
		for _, st := range []domain.EventStatus{domain.StatusPendingReview, domain.StatusOnSale, domain.StatusSoldOut, domain.StatusClosed, domain.StatusCompleted, domain.StatusCancelled} {
			evt := createValidBaseEvent(t)
			evt.Status = st
			if err := evt.UpdateDetails("T", "", "", newStart, newSale, nil); !errors.Is(err, domain.ErrEventNotEditable) {
				t.Fatalf("%s: err = %v, muon ErrEventNotEditable", st, err)
			}
		}
	})

	t.Run("tieu de rong bi tu choi va khong doi du lieu", func(t *testing.T) {
		evt := createValidBaseEvent(t)
		old := evt.Title
		if err := evt.UpdateDetails("   ", "", "", newStart, newSale, nil); !errors.Is(err, domain.ErrInvalidTitle) {
			t.Fatalf("err = %v", err)
		}
		if evt.Title != old {
			t.Fatal("tieu de bi doi du loi")
		}
	})
}

func TestEvent_AddTier_VaUpdateTierQuota_TrangThaiKhongChoSua(t *testing.T) {
	t.Run("AddTier khi ON_SALE bi chan", func(t *testing.T) {
		evt := createValidBaseEvent(t)
		evt.Status = domain.StatusOnSale
		if err := evt.AddTier(domain.TicketTier{ID: uuid.New(), Name: "VIP", Quota: 10}); !errors.Is(err, domain.ErrEventNotEditable) {
			t.Fatalf("err = %v", err)
		}
		if len(evt.Tiers) != 0 {
			t.Fatal("tier khong duoc them")
		}
	})

	t.Run("UpdateTierQuota quota khong hop le", func(t *testing.T) {
		evt := createValidBaseEvent(t)
		for _, q := range []int{0, -3} {
			if err := evt.UpdateTierQuota(uuid.New(), q); !errors.Is(err, domain.ErrInvalidQuota) {
				t.Fatalf("quota %d: err = %v", q, err)
			}
		}
	})

	t.Run("UpdateTierQuota tier khong ton tai", func(t *testing.T) {
		evt := createValidBaseEvent(t)
		if err := evt.UpdateTierQuota(uuid.New(), 10); !errors.Is(err, domain.ErrTierNotFound) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("UpdateTierQuota khi CLOSED/CANCELLED bi chan", func(t *testing.T) {
		for _, st := range []domain.EventStatus{domain.StatusPendingReview, domain.StatusClosed, domain.StatusCompleted, domain.StatusCancelled} {
			evt := createValidBaseEvent(t)
			tier := domain.TicketTier{ID: uuid.New(), Name: "A", Quota: 10}
			evt.Tiers = append(evt.Tiers, tier)
			evt.Status = st
			if err := evt.UpdateTierQuota(tier.ID, 20); !errors.Is(err, domain.ErrEventNotEditable) {
				t.Fatalf("%s: err = %v", st, err)
			}
			if evt.Tiers[0].Quota != 10 {
				t.Fatalf("%s: quota bi doi", st)
			}
		}
	})
}

func TestValidateDeclaredMedia(t *testing.T) {
	tests := []struct {
		name     string
		mime     string
		size     int64
		wantMime string
		wantErr  error
	}{
		{"jpeg", "image/jpeg", 1024, "image/jpeg", nil},
		{"jpg alias chuan hoa thanh jpeg", "IMAGE/JPG", 1024, "image/jpeg", nil},
		{"png co khoang trang", "  image/png ", 1024, "image/png", nil},
		{"dung bang gioi han 5MiB", "image/png", domain.MaxEventImageBytes, "image/png", nil},
		{"size 0", "image/png", 0, "", domain.ErrEmptyMedia},
		{"size am", "image/png", -1, "", domain.ErrEmptyMedia},
		{"vuot 5MiB", "image/png", domain.MaxEventImageBytes + 1, "", domain.ErrMediaTooLarge},
		{"gif khong ho tro", "image/gif", 100, "", domain.ErrUnsupportedMediaType},
		{"mime rong", "", 100, "", domain.ErrUnsupportedMediaType},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.ValidateDeclaredMedia(tc.mime, tc.size)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, muon %v", err, tc.wantErr)
			}
			if got != tc.wantMime {
				t.Fatalf("mime = %q, muon %q", got, tc.wantMime)
			}
		})
	}
}

func TestDetectAndValidateImage_QuaGioiHanKichThuoc(t *testing.T) {
	big := append([]byte{0xFF, 0xD8, 0xFF}, bytes.Repeat([]byte{0}, int(domain.MaxEventImageBytes))...)
	if _, _, err := domain.DetectAndValidateImage(big); !errors.Is(err, domain.ErrMediaTooLarge) {
		t.Fatalf("err = %v, muon ErrMediaTooLarge", err)
	}
}

func TestBuildPrewarmPlan_CungGioMoBanXepTheoID(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	lo := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	hi := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	at := now.Add(10 * time.Minute)
	// Dua theo thu tu nguoc de chung minh viec sap xep (khong phu thuoc thu tu dau vao).
	plan := domain.BuildPrewarmPlan(now, 30*time.Minute, 15*time.Minute, []domain.PrewarmEventCandidate{
		{ID: hi, Status: domain.StatusScheduled, SaleStartAt: at},
		{ID: lo, Status: domain.StatusScheduled, SaleStartAt: at},
		{ID: uuid.New(), Status: domain.StatusScheduled, SaleStartAt: now.Add(5 * time.Minute)},
	}, nil)
	if len(plan.ActiveEvents) != 3 {
		t.Fatalf("active = %d", len(plan.ActiveEvents))
	}
	if !plan.ActiveEvents[0].SaleStartAt.Equal(now.Add(5 * time.Minute)) {
		t.Fatal("su kien mo ban som hon phai dung truoc")
	}
	if plan.ActiveEvents[1].ID != lo || plan.ActiveEvents[2].ID != hi {
		t.Fatalf("cung gio mo ban phai xep theo ID tang dan: %v, %v", plan.ActiveEvents[1].ID, plan.ActiveEvents[2].ID)
	}
}

func TestFinalizeDerived_CacBienDacBiet(t *testing.T) {
	saleStart := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	t.Run("ban lo quota thi Remaining khong am", func(t *testing.T) {
		m := domain.PostSaleMetrics{Commerce: domain.CommerceMetrics{
			Tiers: []domain.TierReportMetric{{Quota: 10, Sold: 12}},
		}}
		m.FinalizeDerived(nil)
		if got := m.Commerce.Tiers[0].Remaining; got != 0 {
			t.Fatalf("Remaining = %d, muon 0", got)
		}
		if m.Commerce.Tiers[0].Currency != "VND" {
			t.Fatalf("currency mac dinh = %q", m.Commerce.Tiers[0].Currency)
		}
	})

	t.Run("currency tong lay tu tier dau tien khi de trong", func(t *testing.T) {
		m := domain.PostSaleMetrics{Commerce: domain.CommerceMetrics{
			Tiers: []domain.TierReportMetric{{Quota: 10, Sold: 1, Currency: "USD"}},
		}}
		m.FinalizeDerived(nil)
		if m.Commerce.Currency != "USD" {
			t.Fatalf("currency = %q, muon USD", m.Commerce.Currency)
		}
	})

	t.Run("khong co tier thi currency la VND", func(t *testing.T) {
		m := domain.PostSaleMetrics{}
		m.FinalizeDerived(nil)
		if m.Commerce.Currency != "VND" || m.Commerce.SellOutSeconds != nil {
			t.Fatalf("commerce = %+v", m.Commerce)
		}
	})

	t.Run("ban het truoc gio mo ban thi sell-out ve 0 giay", func(t *testing.T) {
		paid := saleStart.Add(-time.Minute) // du lieu lech dong ho
		m := domain.PostSaleMetrics{
			SaleStartAt: saleStart,
			Commerce: domain.CommerceMetrics{
				TicketsSold: 10,
				Tiers:       []domain.TierReportMetric{{Quota: 10, Sold: 10}},
			},
		}
		m.FinalizeDerived(&paid)
		if m.Commerce.SellOutSeconds == nil || *m.Commerce.SellOutSeconds != 0 {
			t.Fatalf("SellOutSeconds = %v, muon 0", m.Commerce.SellOutSeconds)
		}
	})

	t.Run("ban het dung tinh giay tu luc mo ban", func(t *testing.T) {
		paid := saleStart.Add(90 * time.Second)
		m := domain.PostSaleMetrics{
			SaleStartAt: saleStart,
			Commerce: domain.CommerceMetrics{
				TicketsSold: 10, PaidOrders: 2, GrossRevenueCents: 1000,
				Tiers: []domain.TierReportMetric{{Quota: 10, Sold: 10}},
			},
		}
		m.FinalizeDerived(&paid)
		if m.Commerce.SellOutSeconds == nil || *m.Commerce.SellOutSeconds != 90 {
			t.Fatalf("SellOutSeconds = %v, muon 90", m.Commerce.SellOutSeconds)
		}
		if m.Commerce.AverageOrderValueCents != 500 || m.Commerce.OverallFillRatePercent != 100 {
			t.Fatalf("AOV/fill sai: %+v", m.Commerce)
		}
	})

	t.Run("phieu roi lon nhat: so lieu lech khong tao ti le roi am", func(t *testing.T) {
		m := domain.PostSaleMetrics{Funnel: domain.FunnelMetrics{
			LobbyCount: 10, AdmittedCount: 15, HoldCreatedCount: 5, PaidOrdersCount: 1,
		}}
		m.FinalizeDerived(nil)
		// lobby->admitted: roi am bi chan ve 0; admitted->hold: 66.67%; hold->paid: 80%.
		if m.Funnel.BiggestDropStage != "hold_to_paid" || m.Funnel.BiggestDropRate != 80 {
			t.Fatalf("drop = %s %.2f", m.Funnel.BiggestDropStage, m.Funnel.BiggestDropRate)
		}
	})

	t.Run("khong co du lieu phieu thi stage la none", func(t *testing.T) {
		m := domain.PostSaleMetrics{}
		m.FinalizeDerived(nil)
		if m.Funnel.BiggestDropStage != "none" || m.Funnel.BiggestDropRate != 0 {
			t.Fatalf("drop = %s %.2f", m.Funnel.BiggestDropStage, m.Funnel.BiggestDropRate)
		}
	})
}
