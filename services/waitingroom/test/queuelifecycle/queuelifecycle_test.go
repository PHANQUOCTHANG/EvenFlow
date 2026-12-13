//go:build integration

// Package queuelifecycle kiem vong doi hang cho voi Redis that, qua chinh cac script Lua production:
// LOBBY truoc T0 (BR-Q1), lottery tai T0 (BR-Q1, Q5.7), noi duoi FIFO sau T0 (BR-Q2), join lai
// idempotent (BR-Q3), poll_after_ms theo rank (BR-Q4) va suat admit het han (BR-Q7).
//
// Bang test case tuong ung: docs/kiem-thu/test-cases-waiting-room.md (TC-WR-xx).
package queuelifecycle

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/libs/go/testx"
	redisadapter "github.com/eventflow/eventflow/services/waitingroom/internal/adapter/redis"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testx.Shutdown()
	os.Exit(code)
}

const epoch = 1

type env struct {
	q   *redisadapter.Queue
	rdb *redis.Client
	ev  string
	ctx context.Context
}

func setup(t *testing.T) *env {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: testx.Redis(t)})
	t.Cleanup(func() { _ = rdb.Close() })
	q, err := redisadapter.NewQueue(context.Background(), rdb, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	// Hau to duy nhat: Redis container dung chung ca tien trinh, nen chay lap (-count=N) voi cung ten
	// test se doc lai du lieu cua lan truoc neu ma su kien chi dua vao t.Name().
	ev := fmt.Sprintf("lc-%s-%d", strings.ReplaceAll(t.Name(), "/", "-"), time.Now().UnixNano())
	e := &env{q: q, rdb: rdb, ev: ev, ctx: context.Background()}
	// Nhiem ky leader that de goi Shuffle / Admit qua fencing nhu controller production.
	if err := rdb.Set(e.ctx, e.key("leader_epoch"), epoch, 0).Err(); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) key(suffix string) string { return "wr:{" + e.ev + "}:" + suffix }

// beforeT0 dat gio mo ban 1 gio nua: join vao LOBBY.
func (e *env) beforeT0(t *testing.T) {
	t.Helper()
	ms := time.Now().Add(time.Hour).UnixMilli()
	if err := e.rdb.HSet(e.ctx, e.key("meta"), "sale_start_ms", ms).Err(); err != nil {
		t.Fatal(err)
	}
}

// afterT0 dat gio mo ban da qua: join noi duoi FIFO.
func (e *env) afterT0(t *testing.T) {
	t.Helper()
	if err := e.rdb.HSet(e.ctx, e.key("meta"), "sale_start_ms", 1).Err(); err != nil {
		t.Fatal(err)
	}
}

func identity(i int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", i) }

func newToken(i int) string { return fmt.Sprintf("tok-%04d", i) }

func (e *env) join(t *testing.T, identityID, token string) redisadapter.JoinResult {
	t.Helper()
	r, err := e.q.Join(e.ctx, e.ev, identityID, token)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (e *env) status(t *testing.T, token string) domain.Position {
	t.Helper()
	p, err := e.q.Status(e.ctx, e.ev, token)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (e *env) shuffle(t *testing.T, seed int64) int64 {
	t.Helper()
	n, err := e.q.Fenced(epoch).Shuffle(e.ctx, e.ev, seed)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) admit(t *testing.T, batch int) []string {
	t.Helper()
	got, err := e.q.Fenced(epoch).Admit(e.ctx, e.ev, batch, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// joinMany ghi danh n nguoi (identity 1..n, token tok-0001..), tra ve token theo thu tu vao.
func (e *env) joinMany(t *testing.T, n int) []string {
	t.Helper()
	toks := make([]string, n)
	for i := 1; i <= n; i++ {
		toks[i-1] = e.join(t, identity(i), newToken(i)).Token
	}
	return toks
}

// TC-WR-01, BR-Q1: vao truoc T0 thi o LOBBY, khong co so thu tu, khong ETA, poll 15 giay.
func TestTichHop_TruocT0_VaoLobbyKhongCoSoThuTu(t *testing.T) {
	e := setup(t)
	e.beforeT0(t)

	r := e.join(t, identity(1), newToken(1))
	if r.State != domain.StateLobby || r.Rank != -1 || !r.IsNew {
		t.Fatalf("join truoc T0 = %+v, muon LOBBY, rank -1, is_new", r)
	}
	p := e.status(t, r.Token)
	if p.State != domain.StateLobby || p.Rank != -1 || p.EtaSeconds != -1 || p.PollAfterMs != 15000 {
		t.Fatalf("status LOBBY = %+v, muon rank -1, eta -1, poll 15000", p)
	}
	if n, _ := e.rdb.ZCard(e.ctx, e.key("queue")).Result(); n != 0 {
		t.Fatalf("truoc T0 hang FIFO phai rong, co %d", n)
	}
}

// TC-WR-02, BR-Q1: lottery cap rank 1..N cho dung N nguoi trong LOBBY, xoa LOBBY.
func TestTichHop_Lottery_CapDuRankChoMoiNguoiTrongLobby(t *testing.T) {
	e := setup(t)
	e.beforeT0(t)
	const n = 50
	toks := e.joinMany(t, n)

	if got := e.shuffle(t, 42); got != n {
		t.Fatalf("shuffle tra %d, muon %d", got, n)
	}
	seen := map[int64]bool{}
	for _, tok := range toks {
		p := e.status(t, tok)
		if p.State != domain.StateQueued || p.Rank < 1 || p.Rank > n {
			t.Fatalf("sau lottery %s = %+v, muon QUEUED rank 1..%d", tok, p, n)
		}
		if seen[p.Rank] {
			t.Fatalf("rank %d bi cap hai lan", p.Rank)
		}
		seen[p.Rank] = true
	}
	if c, _ := e.rdb.SCard(e.ctx, e.key("lobby")).Result(); c != 0 {
		t.Fatalf("LOBBY con %d nguoi sau lottery", c)
	}
	if v, _ := e.rdb.HGet(e.ctx, e.key("meta"), "lottery_size").Result(); v != fmt.Sprint(n) {
		t.Fatalf("lottery_size = %q, muon %d", v, n)
	}
}

// TC-WR-03, BR-Q1 / Q5.7: lottery chi chay mot lan; goi lai (vd doi leader) khong xao tron lai.
func TestTichHop_Lottery_GoiLaiLaNoOp(t *testing.T) {
	e := setup(t)
	e.beforeT0(t)
	toks := e.joinMany(t, 20)
	e.shuffle(t, 7)

	before := make([]int64, len(toks))
	for i, tok := range toks {
		before[i] = e.status(t, tok).Rank
	}
	if got := e.shuffle(t, 99999); got != 0 {
		t.Fatalf("shuffle lan 2 tra %d, muon 0 (no-op)", got)
	}
	for i, tok := range toks {
		if r := e.status(t, tok).Rank; r != before[i] {
			t.Fatalf("%s doi rank %d -> %d sau shuffle lan 2", tok, before[i], r)
		}
	}
}

// TC-WR-04, BR-Q1: vao som khong co loi the. Lap lottery 200 lan voi 200 seed: nguoi vao LOBBY
// DAU TIEN phai roi vao moi vi tri 1..10, va dung dau khong qua thuong xuyen (ky vong 20/200).
func TestTichHop_Lottery_VaoSomKhongCoLoiThe(t *testing.T) {
	e := setup(t)
	const people, rounds = 10, 200
	hist := make([]int, people+1)
	base := e.ev

	for seed := 1; seed <= rounds; seed++ {
		e.ev = fmt.Sprintf("%s-%d", base, seed)
		if err := e.rdb.Set(e.ctx, e.key("leader_epoch"), epoch, 0).Err(); err != nil {
			t.Fatal(err)
		}
		e.beforeT0(t)
		toks := e.joinMany(t, people)
		e.shuffle(t, int64(seed))
		hist[e.status(t, toks[0]).Rank]++
	}
	t.Logf("vi tri cua nguoi vao dau tien qua %d lan lottery (rank 1..%d): %v", rounds, people, hist[1:])

	for r := 1; r <= people; r++ {
		if hist[r] == 0 {
			t.Fatalf("nguoi vao dau tien chua tung o rank %d trong %d lan: lottery khong ngau nhien (%v)", r, rounds, hist[1:])
		}
	}
	// Ky vong 20. Nguong rong (5..45) de khong flaky, nhung bat duoc loi "vao som luon dung dau".
	if hist[1] < 5 || hist[1] > 45 {
		t.Fatalf("nguoi vao dau tien dung rank 1 %d/%d lan, ky vong ~%d", hist[1], rounds, rounds/people)
	}
}

// TC-WR-05, BR-Q2: sau T0, nguoi moi noi duoi FIFO SAU toan bo nhom lottery, theo dung thu tu vao.
func TestTichHop_SauT0_NoiDuoiSauNhomLottery(t *testing.T) {
	e := setup(t)
	e.beforeT0(t)
	e.joinMany(t, 5)
	e.shuffle(t, 3)
	e.afterT0(t)

	for i := 6; i <= 8; i++ {
		r := e.join(t, identity(i), newToken(i))
		want := int64(i) // 5 nguoi lottery + thu tu vao
		if r.State != domain.StateQueued || r.Rank != want {
			t.Fatalf("join sau T0 thu %d = %+v, muon QUEUED rank %d", i-5, r, want)
		}
	}
}

// TC-WR-06, BR-Q3: join lai (tab / thiet bi khac) tra dung token va rank cu, khong tao cho thu hai.
func TestTichHop_JoinLai_IdempotentKhongNhanBanCho(t *testing.T) {
	t.Run("LOBBY", func(t *testing.T) {
		e := setup(t)
		e.beforeT0(t)
		first := e.join(t, identity(1), newToken(1))
		again := e.join(t, identity(1), "tok-khac")
		if again.Token != first.Token || again.State != domain.StateLobby || again.IsNew {
			t.Fatalf("join lai = %+v, muon token cu %q, LOBBY, is_new=false", again, first.Token)
		}
		if c, _ := e.rdb.SCard(e.ctx, e.key("lobby")).Result(); c != 1 {
			t.Fatalf("LOBBY co %d cho, muon 1", c)
		}
	})
	t.Run("QUEUED", func(t *testing.T) {
		e := setup(t)
		e.afterT0(t)
		e.joinMany(t, 3)
		first := e.join(t, identity(9), newToken(9))
		again := e.join(t, identity(9), "tok-khac")
		if again.Token != first.Token || again.Rank != first.Rank || again.State != domain.StateQueued || again.IsNew {
			t.Fatalf("join lai = %+v, muon token %q rank %d, is_new=false", again, first.Token, first.Rank)
		}
		if c, _ := e.rdb.ZCard(e.ctx, e.key("queue")).Result(); c != 4 {
			t.Fatalf("hang co %d cho, muon 4", c)
		}
	})
}

// TC-WR-07, BR-Q4: poll_after_ms do server quyet theo rank; bien 499 / 500.
func TestTichHop_PollAfterMs_TheoRank(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	toks := e.joinMany(t, 500)

	cases := []struct {
		rank int
		want int64
	}{{1, 3000}, {499, 3000}, {500, 10000}}
	for _, c := range cases {
		p := e.status(t, toks[c.rank-1])
		if p.Rank != int64(c.rank) || p.PollAfterMs != c.want {
			t.Fatalf("rank %d: %+v, muon poll_after_ms %d", c.rank, p, c.want)
		}
	}
}

// TC-WR-08, Q5.7 + BR-Q7: admit tha dung thu tu rank, cap han 15 phut; nguoi con lai nhich len.
func TestTichHop_Admit_ThaDungThuTuVaCapHan15Phut(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	toks := e.joinMany(t, 5)

	start := time.Now()
	got := e.admit(t, 3)
	if strings.Join(got, ",") != strings.Join(toks[:3], ",") {
		t.Fatalf("admit tha %v, muon dung thu tu %v", got, toks[:3])
	}
	for _, tok := range toks[:3] {
		p := e.status(t, tok)
		exp := time.UnixMilli(p.ExpiresAt)
		if p.State != domain.StateAdmitted || exp.Before(start.Add(15*time.Minute-time.Second)) || exp.After(time.Now().Add(15*time.Minute+time.Second)) {
			t.Fatalf("%s = %+v (het han %s), muon ADMITTED han ~15 phut", tok, p, exp)
		}
	}
	if p := e.status(t, toks[3]); p.State != domain.StateQueued || p.Rank != 1 {
		t.Fatalf("nguoi thu 4 = %+v, muon QUEUED rank 1", p)
	}
	// Dang ADMITTED ma join lai: van la suat cu.
	if r := e.join(t, identity(1), "tok-khac"); r.State != domain.StateAdmitted || r.Token != toks[0] {
		t.Fatalf("join lai khi dang ADMITTED = %+v, muon ADMITTED token %q", r, toks[0])
	}
}

// expireAdmission day han suat admit cua token ve qua khu (gia lap 15 phut troi qua).
func (e *env) expireAdmission(t *testing.T, token string) {
	t.Helper()
	past := float64(time.Now().Add(-time.Second).UnixMilli())
	if err := e.rdb.ZAddXX(e.ctx, e.key("admitted"), redis.Z{Score: past, Member: token}).Err(); err != nil {
		t.Fatal(err)
	}
}

// TC-WR-09, BR-Q7: het 15 phut chua mua thi status bao EXPIRED.
func TestTichHop_HetHanSuatAdmit_StatusBaoExpired(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	tok := e.joinMany(t, 1)[0]
	e.admit(t, 1)
	e.expireAdmission(t, tok)

	if p := e.status(t, tok); p.State != domain.StateExpired {
		t.Fatalf("status sau khi het han = %+v, muon EXPIRED", p)
	}
}

// TC-WR-10, BR-Q7: het han roi join lai thi duoc CHO MOI o CUOI hang (khong uu tien), khong nhan lai
// token chet. Truoc khi sua, join.lua tra ADMITTED + token cu nen client ket o UNKNOWN mai.
func TestTichHop_HetHanSuatAdmit_JoinLaiXepCuoiHang(t *testing.T) {
	e := setup(t)
	e.afterT0(t)
	toks := e.joinMany(t, 3)
	e.admit(t, 1)
	e.expireAdmission(t, toks[0])
	e.status(t, toks[0]) // khach thay EXPIRED

	r := e.join(t, identity(1), "tok-moi")
	if r.State != domain.StateQueued || r.Token == toks[0] || !r.IsNew {
		t.Fatalf("join lai sau khi het han = %+v, muon QUEUED voi token moi (khong phai %q)", r, toks[0])
	}
	if r.Rank != 3 {
		t.Fatalf("join lai sau khi het han o rank %d, muon 3 (sau 2 nguoi con cho)", r.Rank)
	}
	if p := e.status(t, r.Token); p.State != domain.StateQueued || p.Rank != 3 {
		t.Fatalf("status token moi = %+v, muon QUEUED rank 3", p)
	}
}
