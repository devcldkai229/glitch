package unit_test

import (
	"math"
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/discovery"
	"github.com/google/uuid"
)

func TestHLLCountsDistinctAuthors(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 1, 3, 25, 300, 2000} {
		s := discovery.NewHLL()
		ids := make([]uuid.UUID, n)
		for i := range ids {
			ids[i] = uuid.Must(uuid.NewV7())
			s = discovery.HLLAdd(s, ids[i])
		}
		for _, id := range ids { // re-adding never inflates the count
			s = discovery.HLLAdd(s, id)
		}
		got := discovery.HLLCount(s)
		tol := math.Max(1, float64(n)*0.2)
		if math.Abs(float64(got-n)) > tol {
			t.Fatalf("n=%d estimated %d", n, got)
		}
	}
	a, b := discovery.NewHLL(), discovery.NewHLL()
	for i := 0; i < 40; i++ {
		a = discovery.HLLAdd(a, uuid.Must(uuid.NewV7()))
		b = discovery.HLLAdd(b, uuid.Must(uuid.NewV7()))
	}
	if m := discovery.HLLCount(discovery.HLLMerge(a, b)); m < 64 || m > 96 {
		t.Fatalf("merge of 40+40 distinct: %d", m)
	}
}

func TestScores(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	hours := []discovery.Hour{
		{At: now.Add(-1 * time.Hour), Messages: 20, Replies: 5, Threads: 1, Attachments: 2, Joins: 3},
		{At: now.Add(-30 * time.Hour), Messages: 10},
		{At: now.Add(-9 * 24 * time.Hour), Messages: 4},
	}
	s := discovery.Compute(discovery.Inputs{Hours: hours, Now: now, Members: 40, Authors24h: 6, Authors7d: 8}, 100)
	if s.Activity24h != 20+10+3+3 || s.Activity7d != 36+10 || s.ActivityPrev7d != 4 {
		t.Fatalf("activity windows: %+v", s)
	}
	if !s.Eligible || s.Trending <= 0 || s.Rising <= 0 || s.Gem <= 0 {
		t.Fatalf("an active small community ranks: %+v", s)
	}
	solo := discovery.Compute(discovery.Inputs{Hours: hours, Now: now, Members: 40, Authors24h: 1, Authors7d: 1}, 100)
	if solo.Trending >= s.Trending/2 || solo.Rising != 0 || solo.Gem != 0 {
		t.Fatalf("one author is damped and never rising/gem: %+v", solo)
	}
	quiet := discovery.Compute(discovery.Inputs{Hours: []discovery.Hour{{At: now.Add(-2 * time.Hour), Messages: 2}}, Now: now, Members: 5, Authors24h: 1, Authors7d: 1}, 100)
	if quiet.Eligible {
		t.Fatal("2 messages a week is not rankable")
	}
	big := discovery.Compute(discovery.Inputs{Hours: hours, Now: now, Members: 5000, Authors24h: 6, Authors7d: 8}, 100)
	if big.Gem != 0 {
		t.Fatal("a large community is not a hidden gem")
	}
	if discovery.GrowthPct(50, 2) != nil || *discovery.GrowthPct(150, 100) != 50 {
		t.Fatal("growth pct")
	}
}

func TestIntentsAndCategories(t *testing.T) {
	t.Parallel()
	if discovery.Category("tech.ai") != "technology" || discovery.Category("gaming") != "gaming" || discovery.Category("entertainment.music") != "entertainment" {
		t.Fatal("categories")
	}
	coding := discovery.Intents["coding"]
	if !coding.Matches([]string{"tech.programming"}, "vi") || coding.Matches([]string{"lifestyle.food"}, "vi") {
		t.Fatal("coding intent")
	}
	if !discovery.Intents["language"].Matches(nil, "mul") {
		t.Fatal("multilingual communities fit language exchange")
	}
	keys := discovery.Intents["study"].TopicKeys([]string{"learning.history", "tech.ai", "learning.physics"})
	if len(keys) != 2 {
		t.Fatalf("study expands to learning keys: %v", keys)
	}
}

// The WorldSeed backfill (tools/worldseed/src/worldseed/discovery_backfill.py)
// computes the same sketch in Python; these registers pin the shared hash.
func TestHLLMatchesSeedBackfill(t *testing.T) {
	t.Parallel()
	s := discovery.NewHLL()
	for _, id := range []string{"01a13e93-1b58-7a4f-840d-78f7999fda48", "019e2c0c-dc53-7c6d-8f6d-c28ad6514c57", "00000000-0000-0000-0000-000000000001"} {
		s = discovery.HLLAdd(s, uuid.MustParse(id))
	}
	want := map[int]byte{122: 1, 130: 3, 145: 1}
	for i, v := range s {
		if v != want[i] {
			t.Fatalf("register %d = %d, want %d (Go and Python sketches diverged)", i, v, want[i])
		}
	}
}
