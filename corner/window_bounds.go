package corner

import (
	"errors"
	"math"
)

// Window counts consecutive groups of optional centers, separated by
// the side of their first center. A run of length l contributes l-t+1
// windows of length t when l >= t. The windows may overlap.
type Window struct {
	Left, Right uint64
}

// RankInterval encloses the sum of overlap ranks, hence the number of
// mixed products in StarPlan. The endpoints are inclusive.
type RankInterval struct{ Lower, Upper uint64 }

// Estimate minimizes the largest relative error on this interval,
// before floating-point rounding. The known empty case returns zero.
func (r RankInterval) Estimate() float64 {
	if r.Lower == 0 {
		return 0
	}
	l, u := float64(r.Lower), float64(r.Upper)
	return 2 * l * u / (l + u)
}

// RelativeError returns the maximum relative error of the harmonic
// estimate in real arithmetic, rounded to float64 for reporting.
func (r RankInterval) RelativeError() float64 {
	if r.Upper == 0 {
		return 0
	}
	return float64(r.Upper-r.Lower) / (float64(r.Lower) + float64(r.Upper))
}

// ErrWindow signals a count overflow or inconsistent window summaries.
var ErrWindow = errors.New("corner: invalid window counts")

// WindowBounds accepts exact counts of lengths 1..K, in that order,
// for the same matrices as this Incidence. It rejects some inconsistent
// counts but cannot verify their provenance. No window data gives the
// ordinary matching bounds. The worst relative error from just the
// incidence and these K aggregates is at most 1/(2K+3).
func (s Incidence) WindowBounds(windows []Window) (RankInterval, error) {
	if math.MaxUint64-s.Left <= s.Right || s.Left+s.Right > s.Overlaps ||
		(s.Left+s.Right == 0) != (s.Overlaps == 0) {
		return RankInterval{}, ErrWindow
	}
	h := s.Left + s.Right
	result := RankInterval{max(s.Left, s.Right), h}
	if len(windows) == 0 {
		return result, nil
	}

	var n, alternating uint64
	prev := Window{s.Left, s.Right}
	diff := h
	for i, w := range windows {
		if w.Left > prev.Left || w.Right > prev.Right {
			return RankInterval{}, ErrWindow
		}
		sum := w.Left + w.Right
		if i == 0 {
			n = sum
			if n > 0 && n == h {
				return RankInterval{}, ErrWindow
			}
		} else {
			// T_i - T_(i+1) counts the runs of length at least i.
			d := prev.Left + prev.Right - sum
			if d > diff || d > h-n {
				return RankInterval{}, ErrWindow
			}
			diff = d
			if i&1 == 1 {
				alternating += d
			} else {
				alternating -= d
			}
		}
		prev = w
	}
	// Only runs l >= K with l == K (mod 2) contribute a remainder.
	// Each contains K optional centers and a distinct mandatory follower.
	k := uint64(len(windows))
	lo := max(prev.Left, prev.Right) - min(prev.Left, prev.Right)
	hi := min(prev.Left+prev.Right, n/k, h-n, diff, h/(k+1))
	if k&1 == 0 {
		hi = min(hi, alternating)
	}
	if lo > hi {
		return RankInterval{}, ErrWindow
	}
	hi -= (hi - lo) & 1 // direction imbalance has the parity of T_K
	var minOdd, maxOdd uint64
	if k&1 != 0 {
		minOdd, maxOdd = alternating+lo, alternating+hi
	} else {
		minOdd, maxOdd = alternating-hi, alternating-lo
	}
	if minOdd > h-n || minOdd > n {
		return RankInterval{}, ErrWindow
	}
	maxOdd = min(maxOdd, h-n, n)
	maxOdd -= (maxOdd - minOdd) & 1
	result.Lower = max(result.Lower, h-(n+maxOdd)/2)
	result.Upper = h - (n+minOdd)/2
	if result.Lower > result.Upper {
		return RankInterval{}, ErrWindow
	}
	return result, nil
}
