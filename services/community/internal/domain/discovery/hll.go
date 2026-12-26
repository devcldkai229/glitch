// Package discovery holds the pure rules of Home & Discover (GL-ADR-033):
// activity scoring, distinct-author sketches, topic groups and intents. No
// I/O; the application layer feeds it hourly activity rows.
package discovery

import (
	"hash/fnv"
	"math"
	"math/bits"

	"github.com/google/uuid"
)

// HyperLogLog with p=8 (256 one-byte registers, ~6.5% standard error):
// enough to tell 3 authors from 300, small enough to keep per community and
// day. Only hashed register maxima are stored, never a user id, so the
// sketch cannot be turned back into a list of people.
const (
	hllP = 8
	hllM = 1 << hllP
)

// hllSalt keeps the sketch hashes specific to this use.
var hllSalt = []byte("glitch-discovery-authors-v1")

// NewHLL is an empty sketch.
func NewHLL() []byte { return make([]byte, hllM) }

func hash64(id uuid.UUID) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(hllSalt)
	_, _ = h.Write(id[:])
	return mix(h.Sum64())
}

// mix is a 64-bit finaliser (splitmix64): FNV alone spreads the top bits poorly.
func mix(z uint64) uint64 {
	z ^= z >> 30
	z *= 0xbf58476d1ce4e5b9
	z ^= z >> 27
	z *= 0x94d049bb133111eb
	z ^= z >> 31
	return z
}

// HLLAdd records one id; a nil or wrong-sized sketch starts empty.
func HLLAdd(s []byte, id uuid.UUID) []byte {
	if len(s) != hllM {
		s = NewHLL()
	}
	h := hash64(id)
	idx := h >> (64 - hllP)
	w := h<<hllP | 1<<(hllP-1) // guard bit: rho is at most 64-p+1
	rho := byte(bits.LeadingZeros64(w) + 1)
	if rho > s[idx] {
		s[idx] = rho
	}
	return s
}

// HLLMerge folds src into dst (register-wise max) and returns dst.
func HLLMerge(dst, src []byte) []byte {
	if len(dst) != hllM {
		dst = NewHLL()
	}
	if len(src) != hllM {
		return dst
	}
	for i := range dst {
		if src[i] > dst[i] {
			dst[i] = src[i]
		}
	}
	return dst
}

// HLLCount estimates the number of distinct ids (with small-range correction).
func HLLCount(s []byte) int {
	if len(s) != hllM {
		return 0
	}
	alpha := 0.7213 / (1 + 1.079/float64(hllM))
	sum := 0.0
	zeros := 0
	for _, r := range s {
		sum += math.Ldexp(1, -int(r))
		if r == 0 {
			zeros++
		}
	}
	est := alpha * hllM * hllM / sum
	if est <= 2.5*hllM && zeros > 0 {
		est = hllM * math.Log(float64(hllM)/float64(zeros)) // linear counting
	}
	return int(math.Round(est))
}
