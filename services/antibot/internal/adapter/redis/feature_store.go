package redisadapter

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/eventflow/eventflow/services/antibot/internal/domain"
)

const (
	windowTTL       = 5 * time.Minute
	rhythmWindowTTL = 2 * time.Minute
	maxTimestamps   = 10
)

// FeatureStore luu tin hieu cua so ngan tren Redis de R1/R4/R6/R7 chay trong vai ms.
type FeatureStore struct {
	rdb *redis.Client
}

func NewFeatureStore(rdb *redis.Client) *FeatureStore {
	return &FeatureStore{rdb: rdb}
}

func (s *FeatureStore) RecordAndFetch(ctx context.Context, in domain.EvaluationInput) (domain.BehaviorState, error) {
	unblockKey := fmt.Sprintf("ab:unblock:%s:%s", in.EventID, in.IdentityID)
	tsKey := fmt.Sprintf("ab:ts:%s:%s", in.EventID, in.IdentityID)

	pipe := s.rdb.Pipeline()
	unblockedCmd := pipe.Exists(ctx, unblockKey)
	pipe.LPush(ctx, tsKey, in.NowMs)
	pipe.LTrim(ctx, tsKey, 0, maxTimestamps-1)
	pipe.Expire(ctx, tsKey, rhythmWindowTTL)
	tsCmd := pipe.LRange(ctx, tsKey, 0, maxTimestamps-1)

	var devCmd, subCmd, cardCmd, seatCmd *redis.IntCmd
	if in.DeviceFP != "" {
		k := fmt.Sprintf("ab:dev:%s:%s", in.EventID, in.DeviceFP)
		pipe.SAdd(ctx, k, in.IdentityID)
		pipe.Expire(ctx, k, windowTTL)
		devCmd = pipe.SCard(ctx, k)
	}
	if sub := domain.Subnet24(in.IP); sub != "" {
		k := fmt.Sprintf("ab:sub:%s:%s", in.EventID, sub)
		pipe.SAdd(ctx, k, in.IdentityID)
		pipe.Expire(ctx, k, windowTTL)
		subCmd = pipe.SCard(ctx, k)
	}
	if in.Signals.CardHash != "" {
		k := fmt.Sprintf("ab:card:%s", in.Signals.CardHash)
		pipe.SAdd(ctx, k, in.IdentityID)
		pipe.Expire(ctx, k, 24*time.Hour)
		cardCmd = pipe.SCard(ctx, k)
	}
	if in.Signals.SeatSequenceHash != "" {
		k := fmt.Sprintf("ab:seat:%s:%s", in.EventID, in.Signals.SeatSequenceHash)
		seatCmd = pipe.Incr(ctx, k)
		pipe.Expire(ctx, k, 30*time.Minute)
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return domain.BehaviorState{}, err
	}

	var st domain.BehaviorState
	st.Unblocked = unblockedCmd.Val() > 0

	rawTS := tsCmd.Val()
	// LPush dua moi nhat len dau -> dao nguoc thanh tang dan theo thoi gian.
	st.RequestTimestampsMs = make([]int64, 0, len(rawTS))
	for i := len(rawTS) - 1; i >= 0; i-- {
		if n, err := strconv.ParseInt(rawTS[i], 10, 64); err == nil {
			st.RequestTimestampsMs = append(st.RequestTimestampsMs, n)
		}
	}
	if devCmd != nil {
		st.DeviceIdentityCount = int(devCmd.Val())
	}
	if subCmd != nil {
		st.SubnetIdentityCount = int(subCmd.Val())
	}
	if cardCmd != nil {
		st.CardIdentityCount = int(cardCmd.Val())
	}
	if seatCmd != nil {
		st.SeatRepeatCount = int(seatCmd.Val())
	}
	return st, nil
}

func (s *FeatureStore) MarkUnblocked(ctx context.Context, eventID, identityID string, ttl time.Duration) error {
	k := fmt.Sprintf("ab:unblock:%s:%s", eventID, identityID)
	return s.rdb.Set(ctx, k, "1", ttl).Err()
}
