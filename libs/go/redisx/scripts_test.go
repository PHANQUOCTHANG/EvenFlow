package redisx

import (
	"context"
	"embed"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
)

//go:embed testdata
var testScriptsFS embed.FS

// noscriptErr gia loi do server Redis tra ve. go-redis chi fallback sang EVAL khi loi
// thoa redis.Error (co RedisError()); errors.New thi khong, nen Run se khong fallback.
type noscriptErr string

func (e noscriptErr) Error() string { return string(e) }
func (noscriptErr) RedisError()     {}

type fakeScripter struct {
	redis.Scripter
	loadCalls    []string
	loadErr      error
	evalShaCalls int
	evalCalls    int
	lastKeys     []string
	lastArgs     []any
	noscriptOnce bool
	result       any
}

func (f *fakeScripter) ScriptLoad(ctx context.Context, script string) *redis.StringCmd {
	f.loadCalls = append(f.loadCalls, script)
	if f.loadErr != nil {
		return redis.NewStringResult("", f.loadErr)
	}
	return redis.NewStringResult("deadbeef", nil)
}

func (f *fakeScripter) EvalSha(ctx context.Context, _ string, keys []string, args ...any) *redis.Cmd {
	f.evalShaCalls++
	f.lastKeys = slices.Clone(keys)
	f.lastArgs = slices.Clone(args)
	if f.noscriptOnce {
		f.noscriptOnce = false
		return redis.NewCmdResult(nil, noscriptErr("NOSCRIPT No matching script. Please use EVAL."))
	}
	return redis.NewCmdResult(f.result, nil)
}

func (f *fakeScripter) Eval(ctx context.Context, _ string, keys []string, args ...any) *redis.Cmd {
	f.evalCalls++
	f.lastKeys = slices.Clone(keys)
	f.lastArgs = slices.Clone(args)
	return redis.NewCmdResult(f.result, nil)
}

func TestScriptSet_LoadFS_LoadsOnlyLuaAndErrorsOnMissingDir(t *testing.T) {
	ss := NewScriptSet(&fakeScripter{})
	if err := ss.LoadFS(testScriptsFS, "testdata"); err != nil {
		t.Fatalf("LoadFS err: %v", err)
	}
	if len(ss.scripts) != 2 || ss.scripts["ping"] == nil || ss.scripts["echo"] == nil || ss.scripts["README"] != nil {
		t.Fatalf("scripts = %+v", ss.scripts)
	}

	if err := ss.LoadFS(testScriptsFS, "missing-dir"); err == nil {
		t.Fatal("expected error for missing directory")
	}
}

func TestScriptSet_Preload_SuccessAndError(t *testing.T) {
	rdb := &fakeScripter{}
	ss := NewScriptSet(rdb)
	if err := ss.LoadFS(testScriptsFS, "testdata"); err != nil {
		t.Fatal(err)
	}
	if err := ss.Preload(context.Background()); err != nil {
		t.Fatalf("Preload err: %v", err)
	}
	if len(rdb.loadCalls) != 2 {
		t.Fatalf("loadCalls = %d, want 2", len(rdb.loadCalls))
	}

	rdbFail := &fakeScripter{loadErr: errors.New("connection refused")}
	ssFail := NewScriptSet(rdbFail)
	_ = ssFail.LoadFS(testScriptsFS, "testdata")
	if err := ssFail.Preload(context.Background()); err == nil || !strings.Contains(err.Error(), "nap script") {
		t.Fatalf("expected wrapped preload error, got %v", err)
	}
}

func TestScriptSet_Run_EvalShaFallbackAndMissingScript(t *testing.T) {
	rdb := &fakeScripter{result: "PONG"}
	ss := NewScriptSet(rdb)
	if err := ss.LoadFS(testScriptsFS, "testdata"); err != nil {
		t.Fatal(err)
	}

	val, err := ss.Run(context.Background(), "ping", []string{"k1"}, "a1").Text()
	if err != nil || val != "PONG" {
		t.Fatalf("val=%q err=%v", val, err)
	}
	if rdb.evalShaCalls != 1 || rdb.evalCalls != 0 {
		t.Fatalf("sha=%d eval=%d", rdb.evalShaCalls, rdb.evalCalls)
	}
	if !slices.Equal(rdb.lastKeys, []string{"k1"}) || len(rdb.lastArgs) != 1 || rdb.lastArgs[0] != "a1" {
		t.Fatalf("keys=%v args=%v", rdb.lastKeys, rdb.lastArgs)
	}

	// Simulate NOSCRIPT from Redis: Script.Run falls back cleanly to EVAL.
	rdbFallback := &fakeScripter{noscriptOnce: true, result: "hello"}
	ssFallback := NewScriptSet(rdbFallback)
	_ = ssFallback.LoadFS(testScriptsFS, "testdata")
	got, err := ssFallback.Run(context.Background(), "echo", nil, "hello").Text()
	if err != nil || got != "hello" || rdbFallback.evalShaCalls != 1 || rdbFallback.evalCalls != 1 {
		t.Fatalf("got=%q err=%v sha=%d eval=%d", got, err, rdbFallback.evalShaCalls, rdbFallback.evalCalls)
	}

	if err := ss.Run(context.Background(), "missing", nil).Err(); err == nil || !strings.Contains(err.Error(), "khong tim thay script") {
		t.Fatalf("expected missing script error, got %v", err)
	}
}
