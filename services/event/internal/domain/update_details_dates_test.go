package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/event/internal/domain"
)

// DEF-UT-004 (EV-202): sua su kien voi ngay dien ra khong sau ngay mo ban phai bi tu choi giong NewEvent
// (ErrInvalidEventDates), khong duoc tra nil roi bo qua am tham.
func TestUpdateDetails_RejectsStartNotAfterSaleStart(t *testing.T) {
	evt := createValidBaseEvent(t)
	oldTitle, oldStart, oldSale := evt.Title, evt.StartsAt, evt.SaleStartAt
	saleStart := time.Now().UTC().Add(72 * time.Hour)

	for name, startsAt := range map[string]time.Time{
		"bang ngay mo ban":  saleStart,
		"truoc ngay mo ban": saleStart.Add(-time.Hour),
	} {
		t.Run(name, func(t *testing.T) {
			err := evt.UpdateDetails("Ten moi", "mo ta", "san moi", startsAt, saleStart, nil)
			if !errors.Is(err, domain.ErrInvalidEventDates) {
				t.Fatalf("err = %v, muon ErrInvalidEventDates", err)
			}
			if evt.Title != oldTitle || !evt.StartsAt.Equal(oldStart) || !evt.SaleStartAt.Equal(oldSale) {
				t.Fatalf("su kien bi doi du lieu khi ngay khong hop le: %+v", evt)
			}
		})
	}
}
