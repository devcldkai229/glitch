package channel

// PositionGapThreshold is the minimum gap for numeric(18,6) fractional inserts (§5.10).
const PositionGapThreshold = 0.000002

// PositionStep is the default spacing when appending or rebalancing.
const PositionStep = 1024.0

// MidPosition returns the midpoint between before and after, and whether a
// same-scope rebalance is required because the gap is exhausted.
func MidPosition(before, after float64) (mid float64, needsRebalance bool) {
	mid = (before + after) / 2
	if after-before < PositionGapThreshold {
		return mid, true
	}
	return mid, false
}
