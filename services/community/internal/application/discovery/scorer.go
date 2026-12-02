package discovery

import (
	"context"
	"sort"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/community/internal/domain/discovery"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// scorerLock is the advisory lock key of the scorer (one worker at a time).
const scorerLock int64 = 0x4449534356 // "DISCV"

// Scorer recomputes scores and the topic pulse every Every (default 10m)
// and purges old buckets once a day.
type Scorer struct {
	Repo      *postgres.DiscoveryRepo
	Every     time.Duration
	Now       func() time.Time
	lastPurge time.Time
}

func (s *Scorer) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Run loops until ctx is done (first pass right away).
func (s *Scorer) Run(ctx context.Context) {
	every := s.Every
	if every <= 0 {
		every = 10 * time.Minute
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := s.RunOnce(ctx); err != nil && ctx.Err() == nil {
			obs.Logf(ctx, "discovery scorer: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RunOnce is one bounded pass (no-op when another worker holds the lock).
func (s *Scorer) RunOnce(ctx context.Context) error {
	unlock, ok, err := s.Repo.TryLock(ctx, scorerLock)
	if err != nil || !ok {
		return err
	}
	defer unlock()
	now := s.now()
	inputs, err := s.Repo.LoadScoreInputs(ctx, now)
	if err != nil {
		return err
	}
	type pre struct {
		in                  *postgres.ScoreInput
		authors24, authors7 int
	}
	pres := make([]pre, 0, len(inputs))
	members := make([]int, 0, len(inputs))
	today := now.Truncate(24 * time.Hour)
	for _, in := range inputs {
		d1 := discovery.NewHLL()
		d7 := discovery.NewHLL()
		for day, sk := range in.Sketches {
			age := today.Sub(day)
			if age <= 24*time.Hour { // today and yesterday ≈ the last 24h
				d1 = discovery.HLLMerge(d1, sk)
			}
			if age < 7*24*time.Hour {
				d7 = discovery.HLLMerge(d7, sk)
			}
		}
		p := pre{in: in, authors24: discovery.HLLCount(d1), authors7: discovery.HLLCount(d7)}
		pres = append(pres, p)
		members = append(members, in.Members)
	}
	gemCap := median(members)
	rows := make([]postgres.ScoreRow, 0, len(pres))
	for _, p := range pres {
		sc := discovery.Compute(discovery.Inputs{Hours: p.in.Hours, Now: now, Members: p.in.Members,
			Authors24h: p.authors24, Authors7d: p.authors7}, gemCap)
		rows = append(rows, postgres.ScoreRow{CommunityID: p.in.CommunityID, Authors7d: p.authors7, Scores: sc})
	}
	// A gem is never also one of the top trending communities.
	sort.Slice(rows, func(i, j int) bool { return rows[i].Trending > rows[j].Trending })
	for i := range rows {
		if i < 20 && rows[i].Trending > 0 && len(rows) > 25 {
			rows[i].Gem = 0
		}
	}
	if err := s.Repo.SaveScores(ctx, rows, now); err != nil {
		return err
	}
	if err := s.Repo.RollupTopics(ctx, now.Add(-14*24*time.Hour)); err != nil {
		return err
	}
	if now.Sub(s.lastPurge) > 24*time.Hour {
		if err := s.Repo.Purge(ctx, now); err != nil {
			return err
		}
		s.lastPurge = now
	}
	return nil
}

func median(v []int) int {
	if len(v) == 0 {
		return 0
	}
	c := append([]int(nil), v...)
	sort.Ints(c)
	return c[len(c)/2]
}
