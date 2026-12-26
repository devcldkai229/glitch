// Package redisboard is the leaderboard read model (GL-ADR-047): one Redis
// sorted set per window and side (member user id, score Coins) with the gift
// counts beside it. Postgres stays the source of truth; a board is rebuilt
// from it whenever it is missing or invalidated, so a lost or flushed Redis
// costs one query, never a wrong ranking.
//
// Keys (all derived from the caller's key k):
//
//	k      ZSET  user → Coins
//	k:g    HASH  user → gifts
//	k:b    built marker (the board exists, maybe empty)
//	k:ok   fresh marker (TTL = freshness; deleted by Invalidate)
//	k:lock rebuild lock (SET NX PX)
package redisboard

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/devcldkai229/glitch/services/commerce/internal/ports"
)

// keep is how long a board's data outlives its freshness: stale data is
// served while one process rebuilds it.
const keep = 24 * time.Hour

// Board implements ports.Board.
type Board struct{ R redis.UniversalClient }

var _ ports.Board = Board{}

// Fresh reports whether k exists and was not invalidated since its build.
func (b Board) Fresh(ctx context.Context, k string) (bool, error) {
	n, err := b.R.Exists(ctx, k+":ok").Result()
	return n == 1, err
}

// Replace builds the board under temporary keys, then renames them in one
// MULTI so readers never see a half-written board.
func (b Board) Replace(ctx context.Context, k string, rows []ports.Supporter, ttl time.Duration) error {
	tmp := k + ":tmp:" + uuid.NewString()
	if len(rows) > 0 {
		members := make([]redis.Z, len(rows))
		gifts := make([]any, 0, 2*len(rows))
		for i, r := range rows {
			members[i] = redis.Z{Score: float64(r.Coins), Member: r.UserID.String()}
			gifts = append(gifts, r.UserID.String(), r.Gifts)
		}
		if _, err := b.R.Pipelined(ctx, func(p redis.Pipeliner) error {
			p.ZAdd(ctx, tmp, members...)
			p.HSet(ctx, tmp+":g", gifts...)
			p.Expire(ctx, tmp, time.Minute)
			p.Expire(ctx, tmp+":g", time.Minute)
			return nil
		}); err != nil {
			return err
		}
	}
	_, err := b.R.TxPipelined(ctx, func(p redis.Pipeliner) error {
		if len(rows) > 0 {
			p.Rename(ctx, tmp, k)
			p.Rename(ctx, tmp+":g", k+":g")
			p.Expire(ctx, k, ttl+keep)
			p.Expire(ctx, k+":g", ttl+keep)
		} else {
			p.Del(ctx, k, k+":g")
		}
		p.Set(ctx, k+":b", 1, ttl+keep)
		p.Set(ctx, k+":ok", 1, ttl)
		return nil
	})
	return err
}

// Top returns the first n rows; ok false when the board was never built.
func (b Board) Top(ctx context.Context, k string, n int) ([]ports.Supporter, bool, error) {
	var built *redis.IntCmd
	var top *redis.ZSliceCmd
	if _, err := b.R.Pipelined(ctx, func(p redis.Pipeliner) error {
		built = p.Exists(ctx, k+":b")
		top = p.ZRevRangeWithScores(ctx, k, 0, int64(n-1))
		return nil
	}); err != nil {
		return nil, false, err
	}
	if built.Val() == 0 {
		return nil, false, nil
	}
	zs := top.Val()
	if len(zs) == 0 {
		return []ports.Supporter{}, true, nil
	}
	ids := make([]string, len(zs))
	for i, z := range zs {
		ids[i], _ = z.Member.(string)
	}
	gifts, err := b.R.HMGet(ctx, k+":g", ids...).Result()
	if err != nil {
		return nil, false, err
	}
	out := make([]ports.Supporter, 0, len(zs))
	for i, z := range zs {
		id, err := uuid.Parse(ids[i])
		if err != nil {
			continue
		}
		out = append(out, ports.Supporter{UserID: id, Coins: int64(z.Score), Gifts: count(gifts[i])})
	}
	return out, true, nil
}

// Rank is user's 1-based place and row (0 when absent).
func (b Board) Rank(ctx context.Context, k string, user uuid.UUID) (int64, ports.Supporter, error) {
	id := user.String()
	var rank *redis.IntCmd
	var score *redis.FloatCmd
	var gifts *redis.StringCmd
	_, err := b.R.Pipelined(ctx, func(p redis.Pipeliner) error {
		rank = p.ZRevRank(ctx, k, id)
		score = p.ZScore(ctx, k, id)
		gifts = p.HGet(ctx, k+":g", id)
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return 0, ports.Supporter{}, err
	}
	if rank.Err() != nil {
		return 0, ports.Supporter{UserID: user}, nil
	}
	return rank.Val() + 1, ports.Supporter{UserID: user, Coins: int64(score.Val()), Gifts: count(gifts.Val())}, nil
}

// Ranks returns each user's 1-based place (0 when absent).
func (b Board) Ranks(ctx context.Context, k string, users []uuid.UUID) (map[uuid.UUID]int64, error) {
	cmds := make([]*redis.IntCmd, len(users))
	_, err := b.R.Pipelined(ctx, func(p redis.Pipeliner) error {
		for i, u := range users {
			cmds[i] = p.ZRevRank(ctx, k, u.String())
		}
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	out := make(map[uuid.UUID]int64, len(users))
	for i, u := range users {
		if cmds[i].Err() == nil {
			out[u] = cmds[i].Val() + 1
		}
	}
	return out, nil
}

// Invalidate drops the fresh markers; the data is served until rebuilt.
func (b Board) Invalidate(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	ok := make([]string, len(keys))
	for i, k := range keys {
		ok[i] = k + ":ok"
	}
	return b.R.Del(ctx, ok...).Err()
}

// Lock takes the rebuild lock of k for ttl.
func (b Board) Lock(ctx context.Context, k string, ttl time.Duration) (bool, error) {
	return b.R.SetNX(ctx, k+":lock", 1, ttl).Result()
}

func count(v any) int64 {
	switch x := v.(type) {
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	case int64:
		return x
	}
	return 0
}
