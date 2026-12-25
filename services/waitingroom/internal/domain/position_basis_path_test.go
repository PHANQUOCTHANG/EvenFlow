package domain_test

// Kiem thu hop trang cho PollInterval theo phuong phap duong co so (basis path).
//
// CFG co 9 nut quyet dinh: 6 so sanh trang thai o switch ngoai (LOBBY, ADMITTED,
// EXPIRED, SOLD_OUT, DROPPED, QUEUED) va 3 so sanh rank o switch trong
// (rank <= 0, rank < 500, rank < 10000). V(G) = 9 + 1 = 10, nen can 10 duong co so.
// Rank duoc chon tai bien (0, 1, 499, 500, 9999, 10000) de ket hop phan tich gia tri bien.
// Nhip poll mong doi lay tu BR-Q4 (docs/01-nghiep-vu.md): truoc T0 15s, gan luot 3s,
// trung binh 10s, xa 30s; trang thai cuoi khong can poll nhanh.

import (
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

func TestPollInterval_BasisPaths(t *testing.T) {
	cases := []struct {
		id    string
		state domain.State
		rank  int64
		want  time.Duration
	}{
		{"P01_Lobby", domain.StateLobby, 0, 15 * time.Second},
		{"P02_Admitted", domain.StateAdmitted, 0, 3 * time.Second},
		{"P03_Expired", domain.StateExpired, 0, 3 * time.Second},
		{"P04_SoldOut", domain.StateSoldOut, 0, 30 * time.Second},
		{"P05_Dropped", domain.StateDropped, 0, 30 * time.Second},
		{"P06_Queued_rank0", domain.StateQueued, 0, 3 * time.Second},
		{"P07_Queued_rank1", domain.StateQueued, 1, 3 * time.Second},
		{"P08_Queued_rank500", domain.StateQueued, 500, 10 * time.Second},
		{"P09_Queued_rank10000", domain.StateQueued, 10000, 30 * time.Second},
		{"P10_Unknown", domain.StateUnknown, 0, 30 * time.Second},
	}
	if len(cases) != 10 {
		t.Fatalf("so duong co so phai bang V(G) = 10, dang co %d", len(cases))
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			if got := domain.PollInterval(c.state, c.rank); got != c.want {
				t.Fatalf("PollInterval(%s, %d) = %v, muon %v", c.state, c.rank, got, c.want)
			}
		})
	}

	// Bo sung gia tri bien hai ben moi nguong (BVA), cung nam tren cac duong P07-P09.
	bien := []struct {
		rank int64
		want time.Duration
	}{{499, 3 * time.Second}, {9999, 10 * time.Second}}
	for _, b := range bien {
		if got := domain.PollInterval(domain.StateQueued, b.rank); got != b.want {
			t.Fatalf("bien rank=%d: %v, muon %v", b.rank, got, b.want)
		}
	}
}
