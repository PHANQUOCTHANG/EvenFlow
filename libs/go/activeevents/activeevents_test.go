package activeevents

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
)

type fakePipeline struct {
	redis.Pipeliner
	delKeys     []string
	saddKey     string
	saddMembers []any
	execErr     error
}

func (f *fakePipeline) Del(_ context.Context, keys ...string) *redis.IntCmd {
	f.delKeys = append(f.delKeys, keys...)
	return redis.NewIntResult(1, nil)
}

func (f *fakePipeline) SAdd(_ context.Context, key string, members ...any) *redis.IntCmd {
	f.saddKey = key
	f.saddMembers = append(f.saddMembers, members...)
	return redis.NewIntResult(int64(len(members)), nil)
}

func (f *fakePipeline) Exec(_ context.Context) ([]redis.Cmder, error) {
	return nil, f.execErr
}

type fakeCmdable struct {
	redis.Cmdable
	members []string
	readErr error
	pipe    *fakePipeline
}

func (f *fakeCmdable) SMembers(_ context.Context, _ string) *redis.StringSliceCmd {
	return redis.NewStringSliceResult(f.members, f.readErr)
}

func (f *fakeCmdable) TxPipeline() redis.Pipeliner {
	return f.pipe
}

func TestUnion_BoTrungBoRongSapXep(t *testing.T) {
	got := Union([]string{"b", "a", ""}, nil, []string{"a", "c"})
	if want := []string{"a", "b", "c"}; !slices.Equal(got, want) {
		t.Fatalf("Union = %v, muon %v", got, want)
	}
	if got := Union(); len(got) != 0 {
		t.Fatalf("Union() = %v, muon rong", got)
	}
}

func TestRead_SapXepRongVaLoi(t *testing.T) {
	got, err := Read(context.Background(), &fakeCmdable{members: []string{"ev-2", "ev-1"}})
	if err != nil || !slices.Equal(got, []string{"ev-1", "ev-2"}) {
		t.Fatalf("got=%v err=%v", got, err)
	}

	empty, err := Read(context.Background(), &fakeCmdable{})
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty=%v err=%v", empty, err)
	}

	_, err = Read(context.Background(), &fakeCmdable{readErr: errors.New("timeout")})
	if err == nil || !strings.Contains(err.Error(), Key) {
		t.Fatalf("expected wrapped key error, got %v", err)
	}
}

func TestReplace_ThayTapTrongTransaction(t *testing.T) {
	p1 := &fakePipeline{}
	if err := Replace(context.Background(), &fakeCmdable{pipe: p1}, []string{"ev-1", "ev-2"}); err != nil {
		t.Fatalf("Replace err: %v", err)
	}
	if !slices.Equal(p1.delKeys, []string{Key}) || p1.saddKey != Key || len(p1.saddMembers) != 2 {
		t.Fatalf("pipeline=%+v", p1)
	}

	p2 := &fakePipeline{}
	if err := Replace(context.Background(), &fakeCmdable{pipe: p2}, nil); err != nil {
		t.Fatalf("Replace empty err: %v", err)
	}
	if !slices.Equal(p2.delKeys, []string{Key}) || len(p2.saddMembers) != 0 {
		t.Fatalf("expected Del only for empty ids, got %+v", p2)
	}

	pErr := &fakePipeline{execErr: errors.New("tx aborted")}
	if err := Replace(context.Background(), &fakeCmdable{pipe: pErr}, []string{"ev-1"}); err == nil || !strings.Contains(err.Error(), Key) {
		t.Fatalf("expected wrapped exec error, got %v", err)
	}
}
