package idem

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Test PostgresStore khong can Postgres that: DB gia tra ve dung cac dong ma
// cau SQL that se tra, de kiem tra cach store dien giai tung truong hop
// (Acquired / Replay / InProgress / Mismatch) va duong loi.

type fakeRow struct {
	vals []any
	err  error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	for i, d := range dest {
		switch p := d.(type) {
		case *string:
			*p = r.vals[i].(string)
		case **int:
			if r.vals[i] == nil {
				*p = nil
			} else {
				v := r.vals[i].(int)
				*p = &v
			}
		case *[]byte:
			*p = r.vals[i].([]byte)
		default:
			panic("kieu dich khong duoc ho tro trong fakeRow")
		}
	}
	return nil
}

type queryCall struct {
	sql  string
	args []any
}

type fakeDB struct {
	rows    []fakeRow // tra lan luot cho tung QueryRow
	queries []queryCall
	execs   []queryCall
	execTag pgconn.CommandTag
	execErr error
}

func (f *fakeDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.execs = append(f.execs, queryCall{sql, args})
	return f.execTag, f.execErr
}

func (f *fakeDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	f.queries = append(f.queries, queryCall{sql, args})
	if len(f.queries) > len(f.rows) {
		return fakeRow{err: errors.New("fakeDB: het dong kich ban")}
	}
	return f.rows[len(f.queries)-1]
}

var testReq = Request{Key: "k1", Endpoint: "POST /v1/holds", Identity: "11111111-2222-3333-4444-555555555555", Hash: "h1"}

func TestPostgresStore_Begin_Acquired(t *testing.T) {
	db := &fakeDB{rows: []fakeRow{{vals: []any{"2026-01-01 00:00:00+00"}}}}
	out, err := NewPostgresStore(db).Begin(context.Background(), testReq, time.Hour, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != Acquired || out.Token != "2026-01-01 00:00:00+00" {
		t.Errorf("outcome = %+v", out)
	}
	a := db.queries[0].args
	if a[0] != "k1" || a[1] != "POST /v1/holds" || a[2] != testReq.Identity || a[3] != "h1" {
		t.Errorf("tham so khong dung: %v", a)
	}
	if a[4] != 3600.0 || a[5] != 30.0 {
		t.Errorf("ttl/lease phai tinh bang giay: %v", a[4:])
	}
}

func TestPostgresStore_Begin_IdentityKhongPhaiUUID_CotLaNull(t *testing.T) {
	db := &fakeDB{rows: []fakeRow{{vals: []any{"tok"}}}}
	req := testReq
	req.Identity = "guest-user"
	if _, err := NewPostgresStore(db).Begin(context.Background(), req, time.Hour, time.Second); err != nil {
		t.Fatal(err)
	}
	if db.queries[0].args[2] != "" {
		t.Errorf("identity khong phai UUID phai gui chuoi rong (NULL), nhan %v", db.queries[0].args[2])
	}
}

func replayRow(t *testing.T, status int, ct string, body []byte) fakeRow {
	t.Helper()
	raw, err := json.Marshal(stored{ContentType: ct, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	return fakeRow{vals: []any{"h1", status, raw}}
}

func TestPostgresStore_Begin_Replay_PhatLaiTungByte(t *testing.T) {
	body := []byte("{ \"b\": 1,\n  \"a\": 2 }") // khoang trang va thu tu khoa phai giu nguyen
	db := &fakeDB{rows: []fakeRow{{err: pgx.ErrNoRows}, replayRow(t, 201, "application/json", body)}}

	out, err := NewPostgresStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != Replay || out.Response.Status != 201 || out.Response.ContentType != "application/json" {
		t.Fatalf("outcome = %+v", out)
	}
	if string(out.Response.Body) != string(body) {
		t.Errorf("body = %q, mong %q", out.Response.Body, body)
	}
}

func TestPostgresStore_Begin_InProgress_KhiChuaCoStatus(t *testing.T) {
	db := &fakeDB{rows: []fakeRow{{err: pgx.ErrNoRows}, {vals: []any{"h1", nil, []byte(nil)}}}}
	out, err := NewPostgresStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != InProgress {
		t.Errorf("state = %v, mong InProgress", out.State)
	}
}

func TestPostgresStore_Begin_Mismatch_KhiHashKhac(t *testing.T) {
	// Hash khac thang hon moi trang thai khac: ke ca khi request cu da xong.
	db := &fakeDB{rows: []fakeRow{{err: pgx.ErrNoRows}, replayRow(t, 200, "x", nil)}}
	req := testReq
	req.Hash = "khac"
	out, err := NewPostgresStore(db).Begin(context.Background(), req, time.Hour, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != Mismatch {
		t.Errorf("state = %v, mong Mismatch", out.State)
	}
}

func TestPostgresStore_Begin_DongBiXoaGiuaChung_ThuLai(t *testing.T) {
	db := &fakeDB{rows: []fakeRow{
		{err: pgx.ErrNoRows}, {err: pgx.ErrNoRows}, // INSERT khong giao + SELECT khong thay: dong vua bi xoa
		{vals: []any{"tok2"}}, // lan thu 2 giu duoc
	}}
	out, err := NewPostgresStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != Acquired || out.Token != "tok2" {
		t.Errorf("outcome = %+v", out)
	}
}

func TestPostgresStore_Begin_ThuLaiToiDaRoiBaoLoi(t *testing.T) {
	var rows []fakeRow
	for i := 0; i < maxBeginAttempts; i++ {
		rows = append(rows, fakeRow{err: pgx.ErrNoRows}, fakeRow{err: pgx.ErrNoRows})
	}
	db := &fakeDB{rows: rows}
	_, err := NewPostgresStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
	if err == nil {
		t.Fatal("mong loi sau khi het so lan thu")
	}
	if len(db.queries) != 2*maxBeginAttempts {
		t.Errorf("so cau lenh = %d, mong %d", len(db.queries), 2*maxBeginAttempts)
	}
}

func TestPostgresStore_Begin_LoiDB(t *testing.T) {
	boom := errors.New("connection reset")
	t.Run("khi giu khoa", func(t *testing.T) {
		db := &fakeDB{rows: []fakeRow{{err: boom}}}
		_, err := NewPostgresStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
		if !errors.Is(err, boom) {
			t.Errorf("loi goc phai duoc boc: %v", err)
		}
	})
	t.Run("khi doc khoa", func(t *testing.T) {
		db := &fakeDB{rows: []fakeRow{{err: pgx.ErrNoRows}, {err: boom}}}
		_, err := NewPostgresStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
		if !errors.Is(err, boom) {
			t.Errorf("loi goc phai duoc boc: %v", err)
		}
	})
	t.Run("response luu bi hong", func(t *testing.T) {
		db := &fakeDB{rows: []fakeRow{{err: pgx.ErrNoRows}, {vals: []any{"h1", 200, []byte("{not json")}}}}
		_, err := NewPostgresStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
		if err == nil || !strings.Contains(err.Error(), "giai ma") {
			t.Errorf("mong loi giai ma, nhan %v", err)
		}
	})
}

func TestPostgresStore_Complete(t *testing.T) {
	res := Response{Status: 201, ContentType: "application/json", Body: []byte(`{"id":1}`)}

	t.Run("luu response theo token", func(t *testing.T) {
		db := &fakeDB{execTag: pgconn.NewCommandTag("UPDATE 1")}
		if err := NewPostgresStore(db).Complete(context.Background(), testReq, "tok", res); err != nil {
			t.Fatal(err)
		}
		a := db.execs[0].args
		if a[0] != "k1" || a[2] != 201 || a[4] != "tok" {
			t.Errorf("tham so: %v", a)
		}
		var st stored
		if err := json.Unmarshal(a[3].([]byte), &st); err != nil || string(st.Body) != `{"id":1}` || st.ContentType != "application/json" {
			t.Errorf("response luu sai: %v %+v", err, st)
		}
	})
	t.Run("0 dong bi anh huong la ErrLeaseLost", func(t *testing.T) {
		db := &fakeDB{execTag: pgconn.NewCommandTag("UPDATE 0")}
		err := NewPostgresStore(db).Complete(context.Background(), testReq, "tok", res)
		if !errors.Is(err, ErrLeaseLost) {
			t.Errorf("mong ErrLeaseLost, nhan %v", err)
		}
	})
	t.Run("loi DB duoc boc", func(t *testing.T) {
		boom := errors.New("down")
		db := &fakeDB{execErr: boom}
		err := NewPostgresStore(db).Complete(context.Background(), testReq, "tok", res)
		if !errors.Is(err, boom) || errors.Is(err, ErrLeaseLost) {
			t.Errorf("loi = %v", err)
		}
	})
}

func TestPostgresStore_Abandon(t *testing.T) {
	db := &fakeDB{execTag: pgconn.NewCommandTag("DELETE 1")}
	if err := NewPostgresStore(db).Abandon(context.Background(), testReq, "tok"); err != nil {
		t.Fatal(err)
	}
	a := db.execs[0].args
	if a[0] != "k1" || a[1] != "POST /v1/holds" || a[2] != "tok" {
		t.Errorf("phai xoa theo (key, endpoint, token): %v", a)
	}

	boom := errors.New("down")
	err := NewPostgresStore(&fakeDB{execErr: boom}).Abandon(context.Background(), testReq, "tok")
	if !errors.Is(err, boom) {
		t.Errorf("loi goc phai duoc boc: %v", err)
	}
}
