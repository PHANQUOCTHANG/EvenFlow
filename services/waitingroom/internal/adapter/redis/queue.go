// Package redisadapter hien thuc kho luu hang cho tren Redis.
//
// Toan bo duong di nong cua phong cho nam trong package nay. Moi thao tac deu
// la MOT lenh Lua atomic -- khong co doc-roi-ghi, nen khong co race du hang tram
// nghin request dap vao cung mot thoi diem.
package redisadapter

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/libs/go/leader"
	"github.com/eventflow/eventflow/libs/go/redisx"
	"github.com/eventflow/eventflow/services/waitingroom/internal/domain"
)

//go:embed script/*.lua
var scriptFS embed.FS

// Queue la kho luu hang cho. Cac thao tac ghi cua admit controller di qua Fenced(epoch).
type Queue struct {
	rdb     *redis.Client
	scripts *redisx.ScriptSet
	ttl     time.Duration
}

func NewQueue(ctx context.Context, rdb *redis.Client, sessionTTL time.Duration) (*Queue, error) {
	ss := redisx.NewScriptSet(rdb)
	if err := ss.LoadFS(scriptFS, "script"); err != nil {
		return nil, err
	}
	if err := ss.Preload(ctx); err != nil {
		return nil, err
	}
	return &Queue{rdb: rdb, scripts: ss, ttl: sessionTTL}, nil
}

// Hash tag {ev} giu moi key cua cung mot su kien tren CUNG MOT shard, nen script
// Lua chay duoc tren Redis Cluster va mot su kien lon khong lam phien su kien khac.
func k(eventID, suffix string) string { return fmt.Sprintf("wr:{%s}:%s", eventID, suffix) }

func (q *Queue) keys(eventID string) []string {
	return []string{
		k(eventID, "tok"), k(eventID, "lobby"), k(eventID, "queue"),
		k(eventID, "seq"), k(eventID, "meta"), k(eventID, "sess"),
		k(eventID, "admitted"), k(eventID, "slow"),
	}
}

// JoinResult la ket qua ghi danh.
type JoinResult struct {
	State domain.State
	Token string
	Rank  int64
	IsNew bool
}

// Join ghi danh mot identity vao phong cho. Idempotent theo BR-Q3.
func (q *Queue) Join(ctx context.Context, eventID, identityID, newToken string) (JoinResult, error) {
	return q.JoinWithLane(ctx, eventID, identityID, newToken, false)
}

// JoinWithLane ghi danh mot identity vao phong cho voi co slowLane (shadow slow lane, EV-176).
// Idempotent theo BR-Q3: neu da co token hop le thi tra ve trang thai/rank cu.
func (q *Queue) JoinWithLane(ctx context.Context, eventID, identityID, newToken string, slowLane bool) (JoinResult, error) {
	slowFlag := "0"
	if slowLane {
		slowFlag = "1"
	}
	res, err := q.scripts.Run(ctx, "join", q.keys(eventID),
		identityID, newToken, time.Now().UnixMilli(), int(q.ttl.Seconds()), slowFlag,
	).Slice()
	if err != nil {
		return JoinResult{}, fmt.Errorf("join queue: %w", err)
	}
	if len(res) != 4 {
		return JoinResult{}, errors.New("join: script tra ve so truong khong dung")
	}
	return JoinResult{
		State: domain.State(toString(res[0])),
		Token: toString(res[1]),
		Rank:  toInt64(res[2]),
		IsNew: toInt64(res[3]) == 1,
	}, nil
}

// Status doc trang thai trong mot round-trip duy nhat.
func (q *Queue) Status(ctx context.Context, eventID, token string) (domain.Position, error) {
	keys := []string{
		k(eventID, "tok"), k(eventID, "queue"), k(eventID, "admitted"),
		k(eventID, "lobby"), k(eventID, "meta"), k(eventID, "dropped"),
	}
	res, err := q.scripts.Run(ctx, "status", keys, token, time.Now().UnixMilli()).Slice()
	if err != nil {
		return domain.Position{}, fmt.Errorf("queue status: %w", err)
	}
	if len(res) != 6 {
		return domain.Position{}, errors.New("status: script tra ve so truong khong dung")
	}
	return domain.Build(
		domain.State(toString(res[0])),
		toInt64(res[1]),
		toInt64(res[2]),
		float64(toInt64(res[3]))/1000.0, // admit_rate luu dang phan nghin de giu do chinh xac
		toInt64(res[4]),
	), nil
}

// Fenced tra ve cac thao tac GHI cua admit controller, gan voi epoch cua nhiem ky leader hien tai.
// Moi lenh ghi mang epoch vao script va bi script tu choi (domain.ErrFenced) neu epoch da cu --
// nen leader cu "dung hinh" roi tinh lai khong the tha them nguoi hay de len nhip cua leader moi.
func (q *Queue) Fenced(epoch int64) *FencedQueue { return &FencedQueue{q: q, epoch: epoch} }

// FencedQueue la Queue nhin tu mot nhiem ky leader. Hien thuc app.Admitter.
type FencedQueue struct {
	q     *Queue
	epoch int64
}

func epochKey(eventID string) string { return k(eventID, "leader_epoch") }

// fenceErr doi loi FENCED cua script thanh domain.ErrFenced de tang app khong phu thuoc Redis.
func fenceErr(op string, err error) error {
	if err == nil {
		return nil
	}
	if leader.IsFenced(err) {
		return fmt.Errorf("%s: %w", op, domain.ErrFenced)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// Admit tha mot lo nguoi vao mua ve. Chi leader (epoch hien tai) thanh cong.
func (f *FencedQueue) Admit(ctx context.Context, eventID string, batch int, ttl time.Duration) ([]string, error) {
	keys := []string{k(eventID, "queue"), k(eventID, "admitted"), k(eventID, "meta"), epochKey(eventID)}
	res, err := f.q.scripts.Run(ctx, "admit", keys,
		batch, time.Now().UnixMilli(), ttl.Milliseconds(), f.epoch).StringSlice()
	if err != nil {
		return nil, fenceErr("admit batch", err)
	}
	return res, nil
}

// Shuffle chay lottery tai T0. An toan khi goi lai (lan sau la no-op) va khi doi leader.
func (f *FencedQueue) Shuffle(ctx context.Context, eventID string, seed int64) (int64, error) {
	keys := []string{k(eventID, "lobby"), k(eventID, "queue"), k(eventID, "meta"), epochKey(eventID), k(eventID, "slow")}
	n, err := f.q.scripts.Run(ctx, "shuffle", keys, seed, f.epoch).Int64()
	if err != nil {
		return 0, fenceErr("shuffle lobby", err)
	}
	return n, nil
}

// SetAdmitRate ghi nhip admit hien tai de status.lua tinh ETA va de leader ke tiep tiep tuc tu do.
func (f *FencedQueue) SetAdmitRate(ctx context.Context, eventID string, ratePerSec float64) error {
	keys := []string{k(eventID, "meta"), epochKey(eventID)}
	err := f.q.scripts.Run(ctx, "set_rate", keys, f.epoch, int64(ratePerSec*1000)).Err()
	return fenceErr("set admit rate", err)
}

func (f *FencedQueue) QueueDepth(ctx context.Context, eventID string) (int64, error) {
	return f.q.QueueDepth(ctx, eventID)
}

// AdmitRate doc nhip admit leader truoc da ghi, de leader moi TIEP TUC thay vi bat dau lai tu san
// (khong thi doi leader giua cao diem keo nhip tu hang tram ve 5 va mat ~50 giay de leo lai).
func (f *FencedQueue) AdmitRate(ctx context.Context, eventID string) (rate float64, ok bool, err error) {
	v, err := f.q.rdb.HGet(ctx, k(eventID, "meta"), "admit_rate").Int64()
	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("doc admit_rate: %w", err)
	}
	return float64(v) / 1000.0, true, nil
}

// RateOverride doc lenh ghi de cua Ops. Nam trong Redis (khong phai trong RAM controller) de
// "tam dung khan cap" song sot qua doi leader va restart: leader moi tu mo van lai la loi an toan.
func (f *FencedQueue) RateOverride(ctx context.Context, eventID string) (rate float64, active bool, err error) {
	vals, err := f.q.rdb.HMGet(ctx, k(eventID, "meta"), "override", "override_rate").Result()
	if err != nil {
		return 0, false, fmt.Errorf("doc override: %w", err)
	}
	if toString(vals[0]) != "1" {
		return 0, false, nil
	}
	return float64(toInt64(vals[1])) / 1000.0, true, nil
}

// SetRateOverride dat lenh ghi de cua Ops (EV-147 se goi tu API). Khong fencing: Ops khong phai leader.
func (q *Queue) SetRateOverride(ctx context.Context, eventID string, ratePerSec float64) error {
	return q.rdb.HSet(ctx, k(eventID, "meta"),
		"override", "1", "override_rate", int64(ratePerSec*1000)).Err()
}

// ClearRateOverride bo ghi de, tra quyen lai cho AIMD.
func (q *Queue) ClearRateOverride(ctx context.Context, eventID string) error {
	return q.rdb.HDel(ctx, k(eventID, "meta"), "override", "override_rate").Err()
}

func (q *Queue) QueueDepth(ctx context.Context, eventID string) (int64, error) {
	return q.rdb.ZCard(ctx, k(eventID, "queue")).Result()
}

// SaleStart doc thoi diem mo ban (T0) cua su kien tu meta. ok=false khi chua co ai
// ghi -- caller phai cho chu KHONG duoc coi la "da qua T0": join.lua doc thieu
// sale_start_ms la 0 va se bo qua LOBBY.
func (q *Queue) SaleStart(ctx context.Context, eventID string) (t time.Time, ok bool, err error) {
	v, err := q.rdb.HGet(ctx, k(eventID, "meta"), "sale_start_ms").Int64()
	if errors.Is(err, redis.Nil) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("doc sale_start_ms: %w", err)
	}
	return time.UnixMilli(v), true, nil
}

// MarkSoldOut dung viec tha them nguoi vao checkout (BR-Q6).
func (q *Queue) MarkSoldOut(ctx context.Context, eventID string) error {
	return q.rdb.HSet(ctx, k(eventID, "meta"), "sold_out", "1").Err()
}

// IsSoldOut kiem tra co meta.sold_out (het ve han, BR-Q6).
// Chi tra true khi sold_out == "1" (khong dung stock_zero vi luc do van con hold co the tra lai kho).
func (q *Queue) IsSoldOut(ctx context.Context, eventID string) (bool, error) {
	v, err := q.rdb.HGet(ctx, k(eventID, "meta"), "sold_out").Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("doc co sold_out: %w", err)
	}
	return v == "1", nil
}

// HeartbeatResult la ket qua cap nhat tin hieu giu cho (EVF-58).
type HeartbeatResult struct {
	State           domain.State
	Rank            int64
	GraceDeadlineMs int64
}

// Heartbeat gia han moc giu cho 90s + 5 phut ke tu thoi diem hien tai.
func (q *Queue) Heartbeat(ctx context.Context, eventID, token string) (HeartbeatResult, error) {
	return q.HeartbeatAt(ctx, eventID, token, time.Now())
}

// HeartbeatAt giong Heartbeat nhung cho phep truyen moc thoi gian khi test.
func (q *Queue) HeartbeatAt(ctx context.Context, eventID, token string, now time.Time) (HeartbeatResult, error) {
	keys := []string{
		k(eventID, "queue"), k(eventID, "admitted"), k(eventID, "lobby"),
		k(eventID, "hb"), k(eventID, "dropped"),
	}
	res, err := q.scripts.Run(ctx, "heartbeat", keys, token, domain.GraceDeadlineMs(now), int(q.ttl.Seconds())).Slice()
	if err != nil {
		return HeartbeatResult{}, fmt.Errorf("queue heartbeat: %w", err)
	}
	if len(res) != 3 {
		return HeartbeatResult{}, errors.New("heartbeat: script tra ve so truong khong dung")
	}
	return HeartbeatResult{
		State:           domain.State(toString(res[0])),
		Rank:            toInt64(res[1]),
		GraceDeadlineMs: toInt64(res[2]),
	}, nil
}

// SweepDroppedAt don cac phien qua han giu cho (90s + 5 phut) thanh DROPPED (dung epoch <= 0 khi test cuc bo).
func (q *Queue) SweepDroppedAt(ctx context.Context, eventID string, now time.Time, limit int64) (int64, error) {
	return q.sweepDropped(ctx, eventID, now, limit, 0)
}

// SweepDropped don cac phien qua han giu cho duoi quyen leader hien tai (EVF-58).
func (f *FencedQueue) SweepDropped(ctx context.Context, eventID string, limit int64) (int64, error) {
	return f.q.sweepDropped(ctx, eventID, time.Now(), limit, f.epoch)
}

func (q *Queue) sweepDropped(ctx context.Context, eventID string, now time.Time, limit, epoch int64) (int64, error) {
	if limit <= 0 {
		limit = 200
	}
	keys := []string{
		k(eventID, "hb"), k(eventID, "queue"), k(eventID, "lobby"),
		k(eventID, "admitted"), k(eventID, "tok"), k(eventID, "sess"),
		k(eventID, "dropped"), epochKey(eventID),
	}
	n, err := q.scripts.Run(ctx, "sweep_dropped", keys, now.UnixMilli(), limit, int(q.ttl.Seconds()), epoch).Int64()
	if err != nil {
		return 0, fenceErr("sweep dropped", err)
	}
	return n, nil
}

func toString(v any) string {
	s, _ := v.(string)
	return s
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case string:
		var out int64
		_, _ = fmt.Sscanf(n, "%d", &out)
		return out
	default:
		return 0
	}
}
