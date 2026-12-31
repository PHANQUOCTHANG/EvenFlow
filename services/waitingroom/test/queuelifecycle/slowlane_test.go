//go:build integration

package queuelifecycle

import (
	"fmt"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

// EV-176: shadow slow_lane xep khach nghi ngo o cuoi hang (ca truoc T0 va sau T0) ma van giu nguyen
// giao dien LOBBY truoc T0 va idempotent BR-Q3.
func TestTichHop_SlowLane_PreAndPostT0Ordering(t *testing.T) {
	e := setup(t)
	e.beforeT0(t)

	// 1. Truoc T0: 2 nguoi thuong + 1 nguoi slow_lane -> tat ca deu thay LOBBY, rank=-1 (shadow).
	n1, err := e.q.JoinWithLane(e.ctx, e.ev, identity(1), newToken(1), false)
	if err != nil {
		t.Fatalf("join n1: %v", err)
	}
	s1, err := e.q.JoinWithLane(e.ctx, e.ev, identity(2), newToken(2), true)
	if err != nil {
		t.Fatalf("join s1 slow: %v", err)
	}
	n2, err := e.q.JoinWithLane(e.ctx, e.ev, identity(3), newToken(3), false)
	if err != nil {
		t.Fatalf("join n2: %v", err)
	}
	for name, r := range map[string]struct {
		state domain.State
		rank  int64
	}{
		"n1": {n1.State, n1.Rank},
		"s1": {s1.State, s1.Rank},
		"n2": {n2.State, n2.Rank},
	} {
		if r.state != domain.StateLobby || r.rank != -1 {
			t.Fatalf("%s truoc T0 = (%s, %d), muon (LOBBY, -1)", name, r.state, r.rank)
		}
	}

	// 2. Tai T0: shuffle xong nhom thuong lottery (1..2) dung truoc s1 (2e12+1).
	e.shuffle(t, 42)
	e.afterT0(t)

	// 3. Sau T0: n3 (thuong) vao sau -> van dung truoc s1 (slow-lane truoc T0) va s2 (slow-lane sau T0).
	s2, err := e.q.JoinWithLane(e.ctx, e.ev, identity(4), newToken(4), true)
	if err != nil {
		t.Fatalf("join s2 slow: %v", err)
	}
	n3, err := e.q.JoinWithLane(e.ctx, e.ev, identity(5), newToken(5), false)
	if err != nil {
		t.Fatalf("join n3 normal: %v", err)
	}

	rN1 := e.status(t, n1.Token).Rank
	rN2 := e.status(t, n2.Token).Rank
	rN3 := e.status(t, n3.Token).Rank
	rS1 := e.status(t, s1.Token).Rank
	rS2 := e.status(t, s2.Token).Rank

	// Thu tu mong doi: {n1, n2} (ranks 1..2) < n3 (rank 3) < s1 (rank 4) < s2 (rank 5)
	if rN1 > 2 || rN2 > 2 || rN3 != 3 || rS1 != 4 || rS2 != 5 {
		t.Fatalf("thu tu sai: n1=%d n2=%d n3=%d s1=%d s2=%d (mong n1/n2<=2, n3=3, s1=4, s2=5)",
			rN1, rN2, rN3, rS1, rS2)
	}

	// 4. BR-Q3: join lai idempotent cho khach slow_lane giu nguyen token va rank.
	rejoin, err := e.q.JoinWithLane(e.ctx, e.ev, identity(4), fmt.Sprintf("tok-rejoin-%d", time.Now().UnixNano()), false)
	if err != nil {
		t.Fatalf("rejoin s2: %v", err)
	}
	if rejoin.Token != s2.Token || rejoin.Rank != rS2 || rejoin.IsNew {
		t.Fatalf("rejoin slow_lane = %+v, muon token=%q rank=%d is_new=false", rejoin, s2.Token, rS2)
	}

	// 5. Admit uu tien nguoi thuong truoc slow_lane.
	admitted, err := e.q.Fenced(epoch).Admit(e.ctx, e.ev, 3, 15*time.Minute)
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	if len(admitted) != 3 {
		t.Fatalf("admitted=%v, muon 3 nguoi thuong", admitted)
	}
	for _, tok := range admitted {
		if tok == s1.Token || tok == s2.Token {
			t.Fatalf("slow_lane token %q bi admit truoc nguoi thuong: %v", tok, admitted)
		}
	}
}
