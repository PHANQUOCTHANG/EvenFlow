package idem

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type stubSQLStep struct {
	cols     []string
	vals     []driver.Value
	queryErr error
	execRows int64
	execErr  error
	affErr   error
}

type stubSQLCall struct {
	query string
	args  []driver.Value
}

type stubSQLConnector struct {
	steps   []stubSQLStep
	queries []stubSQLCall
	execs   []stubSQLCall
	idx     int
}

func (c *stubSQLConnector) next() stubSQLStep {
	if c.idx >= len(c.steps) {
		return stubSQLStep{queryErr: errors.New("stubSQL: het buoc kich ban"), execErr: errors.New("stubSQL: het buoc kich ban")}
	}
	s := c.steps[c.idx]
	c.idx++
	return s
}

func (c *stubSQLConnector) Connect(context.Context) (driver.Conn, error) { return &stubSQLConn{c}, nil }
func (c *stubSQLConnector) Driver() driver.Driver                        { return nil }

type stubSQLConn struct{ c *stubSQLConnector }

func (s *stubSQLConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not used") }
func (s *stubSQLConn) Close() error                        { return nil }
func (s *stubSQLConn) Begin() (driver.Tx, error)           { return nil, errors.New("not used") }

func (s *stubSQLConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	s.c.queries = append(s.c.queries, stubSQLCall{query: query, args: vals})
	step := s.c.next()
	if step.queryErr != nil {
		return nil, step.queryErr
	}
	return &stubSQLRows{cols: step.cols, vals: step.vals}, nil
}

func (s *stubSQLConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	vals := make([]driver.Value, len(args))
	for i, a := range args {
		vals[i] = a.Value
	}
	s.c.execs = append(s.c.execs, stubSQLCall{query: query, args: vals})
	step := s.c.next()
	if step.execErr != nil {
		return nil, step.execErr
	}
	return stubSQLResult{rows: step.execRows, affErr: step.affErr}, nil
}

type stubSQLRows struct {
	cols []string
	vals []driver.Value
	done bool
}

func (r *stubSQLRows) Columns() []string { return r.cols }
func (r *stubSQLRows) Close() error      { return nil }
func (r *stubSQLRows) Next(dest []driver.Value) error {
	if r.done || r.vals == nil {
		return io.EOF
	}
	copy(dest, r.vals)
	r.done = true
	return nil
}

type stubSQLResult struct {
	rows   int64
	affErr error
}

func (r stubSQLResult) LastInsertId() (int64, error) { return 0, nil }
func (r stubSQLResult) RowsAffected() (int64, error) { return r.rows, r.affErr }

func openStubDB(t *testing.T, steps ...stubSQLStep) (*sql.DB, *stubSQLConnector) {
	t.Helper()
	conn := &stubSQLConnector{steps: steps}
	db := sql.OpenDB(conn)
	t.Cleanup(func() { _ = db.Close() })
	return db, conn
}

func replaySQLStep(t *testing.T, status int64, ct string, body []byte) stubSQLStep {
	t.Helper()
	raw, err := json.Marshal(stored{ContentType: ct, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	return stubSQLStep{cols: []string{"request_hash", "status_code", "response"}, vals: []driver.Value{"h1", status, raw}}
}

func TestSQLStore_Begin_AcquiredAndIdentityNull(t *testing.T) {
	db, conn := openStubDB(t, stubSQLStep{cols: []string{"created_at"}, vals: []driver.Value{"2026-01-01 00:00:00+00"}})
	out, err := NewSQLStore(db).Begin(context.Background(), testReq, time.Hour, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != Acquired || out.Token != "2026-01-01 00:00:00+00" {
		t.Fatalf("outcome = %+v", out)
	}
	a := conn.queries[0].args
	if a[0] != "k1" || a[1] != "POST /v1/holds" || a[2] != testReq.Identity || a[3] != "h1" || a[4] != 3600.0 || a[5] != 30.0 {
		t.Fatalf("unexpected args: %v", a)
	}

	db2, conn2 := openStubDB(t, stubSQLStep{cols: []string{"created_at"}, vals: []driver.Value{"tok"}})
	req := testReq
	req.Identity = "not-a-uuid"
	if _, err := NewSQLStore(db2).Begin(context.Background(), req, time.Hour, time.Second); err != nil {
		t.Fatal(err)
	}
	if conn2.queries[0].args[2] != "" {
		t.Fatalf("non-UUID identity must pass empty string (NULL), got %v", conn2.queries[0].args[2])
	}
}

func TestSQLStore_Begin_ReplayInProgressMismatchAndRetry(t *testing.T) {
	body := []byte("{ \"z\": 1,\n  \"a\": 2 }")
	db, _ := openStubDB(t,
		stubSQLStep{cols: []string{"created_at"}}, // no rows -> sql.ErrNoRows
		replaySQLStep(t, 201, "application/json", body),
	)
	out, err := NewSQLStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != Replay || out.Response.Status != 201 || out.Response.ContentType != "application/json" || string(out.Response.Body) != string(body) {
		t.Fatalf("unexpected replay outcome: %+v", out)
	}

	dbIP, _ := openStubDB(t,
		stubSQLStep{cols: []string{"created_at"}},
		stubSQLStep{cols: []string{"request_hash", "status_code", "response"}, vals: []driver.Value{"h1", nil, nil}},
	)
	out, err = NewSQLStore(dbIP).Begin(context.Background(), testReq, time.Hour, time.Second)
	if err != nil || out.State != InProgress {
		t.Fatalf("in-progress got %+v err=%v", out, err)
	}

	dbMis, _ := openStubDB(t,
		stubSQLStep{cols: []string{"created_at"}},
		replaySQLStep(t, 200, "application/json", nil),
	)
	req := testReq
	req.Hash = "different"
	out, err = NewSQLStore(dbMis).Begin(context.Background(), req, time.Hour, time.Second)
	if err != nil || out.State != Mismatch {
		t.Fatalf("mismatch got %+v err=%v", out, err)
	}

	dbRetry, _ := openStubDB(t,
		stubSQLStep{cols: []string{"created_at"}},
		stubSQLStep{cols: []string{"request_hash", "status_code", "response"}},
		stubSQLStep{cols: []string{"created_at"}, vals: []driver.Value{"tok2"}},
	)
	out, err = NewSQLStore(dbRetry).Begin(context.Background(), testReq, time.Hour, time.Second)
	if err != nil || out.State != Acquired || out.Token != "tok2" {
		t.Fatalf("retry got %+v err=%v", out, err)
	}
}

func TestSQLStore_Begin_Errors(t *testing.T) {
	boom := errors.New("connection refused")
	t.Run("begin error", func(t *testing.T) {
		db, _ := openStubDB(t, stubSQLStep{queryErr: boom})
		_, err := NewSQLStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
		if !errors.Is(err, boom) {
			t.Fatalf("got %v, want %v", err, boom)
		}
	})
	t.Run("peek error", func(t *testing.T) {
		db, _ := openStubDB(t, stubSQLStep{cols: []string{"created_at"}}, stubSQLStep{queryErr: boom})
		_, err := NewSQLStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
		if !errors.Is(err, boom) {
			t.Fatalf("got %v, want %v", err, boom)
		}
	})
	t.Run("corrupt json", func(t *testing.T) {
		db, _ := openStubDB(t,
			stubSQLStep{cols: []string{"created_at"}},
			stubSQLStep{cols: []string{"request_hash", "status_code", "response"}, vals: []driver.Value{"h1", int64(200), []byte("{bad")}},
		)
		_, err := NewSQLStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
		if err == nil || !strings.Contains(err.Error(), "giai ma") {
			t.Fatalf("expected decode error, got %v", err)
		}
	})
	t.Run("exhausted attempts", func(t *testing.T) {
		var steps []stubSQLStep
		for range maxBeginAttempts {
			steps = append(steps,
				stubSQLStep{cols: []string{"created_at"}},
				stubSQLStep{cols: []string{"request_hash", "status_code", "response"}},
			)
		}
		db, conn := openStubDB(t, steps...)
		_, err := NewSQLStore(db).Begin(context.Background(), testReq, time.Hour, time.Second)
		if err == nil || len(conn.queries) != 2*maxBeginAttempts {
			t.Fatalf("err=%v queries=%d", err, len(conn.queries))
		}
	})
}

func TestSQLStore_CompleteAndAbandon(t *testing.T) {
	res := Response{Status: 201, ContentType: "application/json", Body: []byte(`{"id":1}`)}
	t.Run("complete passes JSON string", func(t *testing.T) {
		db, conn := openStubDB(t, stubSQLStep{execRows: 1})
		if err := NewSQLStore(db).Complete(context.Background(), testReq, "tok", res); err != nil {
			t.Fatal(err)
		}
		a := conn.execs[0].args
		rawStr, ok := a[3].(string)
		if !ok {
			t.Fatalf("expected string payload for lib/pq JSONB compatibility, got %T", a[3])
		}
		var st stored
		if err := json.Unmarshal([]byte(rawStr), &st); err != nil || string(st.Body) != `{"id":1}` || st.ContentType != "application/json" {
			t.Fatalf("unexpected stored payload: %v %+v", err, st)
		}
		if a[0] != "k1" || a[1] != "POST /v1/holds" || a[2] != int64(201) || a[4] != "tok" {
			t.Fatalf("unexpected args: %v", a)
		}
	})
	t.Run("complete 0 rows returns ErrLeaseLost", func(t *testing.T) {
		db, _ := openStubDB(t, stubSQLStep{execRows: 0})
		err := NewSQLStore(db).Complete(context.Background(), testReq, "tok", res)
		if !errors.Is(err, ErrLeaseLost) {
			t.Fatalf("got %v, want ErrLeaseLost", err)
		}
	})
	t.Run("complete exec and rowsAffected errors", func(t *testing.T) {
		boom := errors.New("down")
		db, _ := openStubDB(t, stubSQLStep{execErr: boom})
		if err := NewSQLStore(db).Complete(context.Background(), testReq, "tok", res); !errors.Is(err, boom) {
			t.Fatalf("got %v, want %v", err, boom)
		}
		db2, _ := openStubDB(t, stubSQLStep{affErr: boom})
		if err := NewSQLStore(db2).Complete(context.Background(), testReq, "tok", res); !errors.Is(err, boom) {
			t.Fatalf("got %v, want %v", err, boom)
		}
	})
	t.Run("abandon", func(t *testing.T) {
		db, conn := openStubDB(t, stubSQLStep{execRows: 1})
		if err := NewSQLStore(db).Abandon(context.Background(), testReq, "tok"); err != nil {
			t.Fatal(err)
		}
		a := conn.execs[0].args
		if a[0] != "k1" || a[1] != "POST /v1/holds" || a[2] != "tok" {
			t.Fatalf("unexpected args: %v", a)
		}
		boom := errors.New("down")
		dbErr, _ := openStubDB(t, stubSQLStep{execErr: boom})
		if err := NewSQLStore(dbErr).Abandon(context.Background(), testReq, "tok"); !errors.Is(err, boom) {
			t.Fatalf("got %v, want %v", err, boom)
		}
	})
}
