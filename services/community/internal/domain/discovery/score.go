package discovery

import (
	"math"
	"time"
)

// Hour is one hourly activity bucket of a community.
type Hour struct {
	At          time.Time
	Messages    int // every message (thread replies included)
	Replies     int // messages that are thread replies
	Threads     int // threads created
	Attachments int // attachments posted
	Joins       int
	Leaves      int
}

// Activity is the weighted value of one hour: conversation depth (replies,
// threads) and shared media count more than a single line.
func Activity(h Hour) float64 {
	return float64(h.Messages) + 2*float64(h.Replies) + 3*float64(h.Threads) + 1.5*float64(h.Attachments)
}

// Inputs are what the scorer knows about one community.
type Inputs struct {
	Hours      []Hour // last 14 days, any order
	Now        time.Time
	Members    int
	Authors24h int
	Authors7d  int
}

// Scores is the recomputed read model row.
type Scores struct {
	Activity24h, Activity7d, ActivityPrev7d float64
	Messages7d, Joins7d                     int
	Trending, Rising, Gem                   float64
	// Eligible: enough real activity to be ranked at all (trending/rising/gems).
	Eligible bool
}

// Thresholds (tuned for small worlds too: below them a list is hidden, never padded).
const (
	TrendingHalfLife = 12 * time.Hour
	MinEligibleAct7d = 5
	MinRisingAuthors = 3
	MinRisingAct7d   = 20
	MinGemAuthors    = 3
)

// Compute derives the scores. gemMemberCap is the median member count of
// eligible communities (a "gem" is smaller than half the field).
func Compute(in Inputs, gemMemberCap int) Scores {
	var s Scores
	day := in.Now.Add(-24 * time.Hour)
	week := in.Now.Add(-7 * 24 * time.Hour)
	prevWeek := in.Now.Add(-14 * 24 * time.Hour)
	trendWindow := in.Now.Add(-72 * time.Hour)
	for _, h := range in.Hours {
		a := Activity(h)
		switch {
		case !h.At.Before(week):
			s.Activity7d += a
			s.Messages7d += h.Messages
			s.Joins7d += h.Joins
			if !h.At.Before(day) {
				s.Activity24h += a
			}
		case !h.At.Before(prevWeek):
			s.ActivityPrev7d += a
		}
		if !h.At.Before(trendWindow) {
			age := in.Now.Sub(h.At).Hours()
			s.Trending += a * math.Exp2(-age/TrendingHalfLife.Hours())
		}
	}
	// One person talking to themselves is not a trend.
	s.Trending *= math.Min(1, float64(in.Authors24h)/3)
	s.Eligible = s.Activity7d >= MinEligibleAct7d

	if in.Authors7d >= MinRisingAuthors && s.Activity7d >= MinRisingAct7d {
		base := float64(in.Members-s.Joins7d) + 10
		if base < 10 {
			base = 10
		}
		growth := (float64(s.Joins7d) + 0.5*float64(in.Authors7d)) / base
		momentum := (s.Activity7d + 5) / (s.ActivityPrev7d + 5)
		s.Rising = growth * momentum
	}
	if in.Authors7d >= MinGemAuthors && (gemMemberCap <= 0 || in.Members <= gemMemberCap) {
		s.Gem = float64(in.Authors7d) / float64(in.Members+5) * math.Log1p(s.Activity7d)
	}
	return s
}

// GrowthPct is the week-over-week activity change in percent (nil when the
// previous week was too quiet to compare honestly).
func GrowthPct(act7d, prev7d float64) *int {
	if prev7d < MinEligibleAct7d {
		return nil
	}
	v := int(math.Round((act7d - prev7d) / prev7d * 100))
	return &v
}
