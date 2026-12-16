package app_test

// Kiem thu hop trang cho CreateHold.execute theo phuong phap duong co so (basis path).
//
// Do thi dong dieu khien (CFG) cua ham co 16 nut quyet dinh (dem tung menh de don,
// tach ca dieu kien ghep `||` va tung nhanh cua switch), nen do phuc tap McCabe
// V(G) = 16 + 1 = 17. Moi subtest duoi day la mot duong co so: duong P01 la luong
// thanh cong, moi duong con lai lat dung MOT nut quyet dinh so voi P01. Ket qua
// mong doi lay tu nghiep vu (BR-O1..BR-O4, docs/01-nghiep-vu.md), khong chep tu code.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/eventflow/eventflow/services/ticketing/internal/app"
	"github.com/eventflow/eventflow/services/ticketing/internal/domain"
	"github.com/eventflow/eventflow/services/ticketing/internal/port"
)

func TestCreateHold_BasisPaths(t *testing.T) {
	loiHaTang := errors.New("ha tang loi")
	holdCu := port.HoldView{OrderID: "order-cu", HoldID: "hold-cu"}

	type kiemTra func(t *testing.T, out port.HoldView, err error, g *fakeGate, r *fakeRepo)

	cases := []struct {
		id    string
		mota  string
		qty   int
		setup func(g *fakeGate, r *fakeRepo)
		check kiemTra
	}{
		{"P01", "luong thanh cong: da admit, so luong hop le, Redis OK, Postgres OK", 2,
			func(g *fakeGate, r *fakeRepo) {},
			func(t *testing.T, out port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if err != nil || out.HoldID == "" || len(r.persistCalls) != 1 {
					t.Fatalf("muon tao hold thanh cong, nhan out=%+v err=%v", out, err)
				}
			}},
		{"P02", "loi khi kiem tra admit -> bao loi ha tang, khong cham ton kho", 2,
			func(g *fakeGate, r *fakeRepo) { g.admitErr = loiHaTang },
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, loiHaTang) || len(g.holdCalls) != 0 {
					t.Fatalf("muon loi ha tang va khong goi Hold, nhan err=%v holds=%d", err, len(g.holdCalls))
				}
			}},
		{"P03", "chua duoc phong cho tha vao -> ErrNotAdmitted", 2,
			func(g *fakeGate, r *fakeRepo) { g.admitted = false },
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, domain.ErrNotAdmitted) || r.configCalls != 0 {
					t.Fatalf("muon ErrNotAdmitted truoc khi doc cau hinh, nhan err=%v", err)
				}
			}},
		{"P04", "khong doc duoc cau hinh ban ve -> tra loi do", 2,
			func(g *fakeGate, r *fakeRepo) { r.cfgErr = loiHaTang },
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, loiHaTang) {
					t.Fatalf("muon loi cau hinh, nhan %v", err)
				}
			}},
		{"P05", "so luong = 0 (bien duoi) -> ErrQuantityNotAllowed", 0,
			func(g *fakeGate, r *fakeRepo) {},
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, domain.ErrQuantityNotAllowed) || len(g.holdCalls) != 0 {
					t.Fatalf("muon ErrQuantityNotAllowed, nhan %v", err)
				}
			}},
		{"P06", "so luong = MaxPerOrder+1 = 5 -> ErrQuantityNotAllowed", 5,
			func(g *fakeGate, r *fakeRepo) {},
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, domain.ErrQuantityNotAllowed) || len(g.holdCalls) != 0 {
					t.Fatalf("muon ErrQuantityNotAllowed, nhan %v", err)
				}
			}},
		{"P07", "khong dem duoc so ve da mua -> tra loi do", 2,
			func(g *fakeGate, r *fakeRepo) { r.countErr = loiHaTang },
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, loiHaTang) || len(g.holdCalls) != 0 {
					t.Fatalf("muon loi dem so ve, nhan %v", err)
				}
			}},
		{"P08", "vuot han muc nguoi nhung dang co hold con han -> tra lai hold cu (BR-O3)", 2,
			func(g *fakeGate, r *fakeRepo) { r.purchased = 3; r.active = holdCu },
			func(t *testing.T, out port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if err != nil || out.HoldID != "hold-cu" || len(g.holdCalls) != 0 {
					t.Fatalf("muon nhan lai hold cu, nhan out=%+v err=%v", out, err)
				}
			}},
		{"P09", "vuot han muc nguoi va khong co hold -> ErrPerIdentityLimit (BR-O4)", 2,
			func(g *fakeGate, r *fakeRepo) { r.purchased = 3 },
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, domain.ErrPerIdentityLimit) || len(g.holdCalls) != 0 {
					t.Fatalf("muon ErrPerIdentityLimit, nhan %v", err)
				}
			}},
		{"P10", "vuot han muc nguoi va tra cuu hold loi -> tra loi do", 2,
			func(g *fakeGate, r *fakeRepo) { r.purchased = 3; r.activeErr = loiHaTang },
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, loiHaTang) {
					t.Fatalf("muon loi tra cuu hold, nhan %v", err)
				}
			}},
		{"P11", "cong Redis loi -> bao 'redis gate', khong ghi Postgres", 2,
			func(g *fakeGate, r *fakeRepo) {
				g.holdFn = func(port.HoldRequest) (port.HoldResult, error) { return port.HoldResult{}, loiHaTang }
			},
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, loiHaTang) || !strings.Contains(err.Error(), "redis gate") || len(r.persistCalls) != 0 {
					t.Fatalf("muon loi redis gate va khong persist, nhan %v", err)
				}
			}},
		{"P12", "Redis bao het ve -> ErrSoldOut, khong ghi Postgres (BR-O1)", 2,
			func(g *fakeGate, r *fakeRepo) {
				g.holdFn = func(port.HoldRequest) (port.HoldResult, error) {
					return port.HoldResult{Status: port.HoldSoldOut}, nil
				}
			},
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, domain.ErrSoldOut) || len(r.persistCalls) != 0 {
					t.Fatalf("muon ErrSoldOut, nhan %v", err)
				}
			}},
		{"P13", "Redis bao dang giu ghe -> tra lai hold dang co (BR-O3)", 2,
			func(g *fakeGate, r *fakeRepo) {
				r.active = holdCu
				g.holdFn = func(port.HoldRequest) (port.HoldResult, error) {
					return port.HoldResult{Status: port.HoldAlreadyHolding}, nil
				}
			},
			func(t *testing.T, out port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if err != nil || out.HoldID != "hold-cu" || len(r.persistCalls) != 0 {
					t.Fatalf("muon nhan lai hold cu, nhan out=%+v err=%v", out, err)
				}
			}},
		{"P14", "Redis tra trang thai la -> bao loi, khong ghi Postgres", 2,
			func(g *fakeGate, r *fakeRepo) {
				g.holdFn = func(port.HoldRequest) (port.HoldResult, error) {
					return port.HoldResult{Status: port.HoldStatus("WEIRD")}, nil
				}
			},
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if err == nil || !strings.Contains(err.Error(), "WEIRD") || len(r.persistCalls) != 0 {
					t.Fatalf("muon loi trang thai la, nhan %v", err)
				}
			}},
		{"P15", "Postgres tu choi (loi khac) -> tra kho Redis dung 1 lan va bao loi", 2,
			func(g *fakeGate, r *fakeRepo) { r.persistErr = loiHaTang },
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, loiHaTang) || len(g.releaseCalls) != 1 {
					t.Fatalf("muon tra kho 1 lan va bao loi, nhan err=%v release=%d", err, len(g.releaseCalls))
				}
			}},
		{"P16", "Postgres tu choi va tra kho Redis cung loi -> van bao loi goc", 2,
			func(g *fakeGate, r *fakeRepo) { r.persistErr = loiHaTang; g.releaseErr = errors.New("release loi") },
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, loiHaTang) || len(g.releaseCalls) != 1 {
					t.Fatalf("muon bao loi goc sau khi thu tra kho, nhan err=%v release=%d", err, len(g.releaseCalls))
				}
			}},
		{"P17", "Postgres bao het kho trong khi Redis con -> tin Postgres, ErrSoldOut (BR-O1)", 2,
			func(g *fakeGate, r *fakeRepo) { r.persistErr = domain.ErrInventoryExhausted },
			func(t *testing.T, _ port.HoldView, err error, g *fakeGate, r *fakeRepo) {
				if !errors.Is(err, domain.ErrSoldOut) || len(g.releaseCalls) != 1 {
					t.Fatalf("muon ErrSoldOut va tra kho, nhan err=%v release=%d", err, len(g.releaseCalls))
				}
			}},
	}

	if len(cases) != 17 {
		t.Fatalf("so duong co so phai bang V(G) = 17, dang co %d", len(cases))
	}
	for _, c := range cases {
		t.Run(c.id+"_"+c.mota, func(t *testing.T) {
			g, r := moiTruongHopLe()
			c.setup(g, r)
			uc := app.NewCreateHold(g, r, loggerBo())
			out, err := uc.Execute(context.Background(), dauVaoHopLe(c.qty))
			c.check(t, out, err, g, r)
		})
	}
}
