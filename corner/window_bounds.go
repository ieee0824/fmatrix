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

// WindowBounds accepts directional counts of lengths 1..K in order.
// Assume exact counts and no further information such as fixed input
// dimensions. Then every integer rank in the interval is realizable.
// ErrWindow indicates inconsistent counts or a sum of centers reaching
// MaxUint64. The worst relative error of Estimate is at most 1/(2K+3).
func (s Incidence) WindowBounds(windows []Window) (RankInterval, error) {
	if math.MaxUint64-s.Left <= s.Right || s.Left+s.Right > s.Overlaps ||
		(s.Left+s.Right == 0) != (s.Overlaps == 0) {
		return RankInterval{}, ErrWindow
	}
	prev := Window{s.Left, s.Right}
	if len(windows) == 0 {
		return RankInterval{max(prev.Left, prev.Right), prev.Left + prev.Right}, nil
	}

	// Split paths after each mandatory center. A block of b centers
	// contributes b, b-1, ..., 1 windows starting at length zero,
	// and has rank ceil(b/2), the alternating sum of this sequence.
	var base, width uint64
	starts := prev
	for i, w := range windows {
		high := max(w.Left, w.Right)
		low := min(prev.Left, prev.Right)
		if low < high {
			return RankInterval{}, ErrWindow
		}
		// Remove windows having a predecessor. The remainder counts
		// blocks of length >= i+1 by the side of their first center.
		next := Window{prev.Left - w.Right, prev.Right - w.Left}
		if next.Left > starts.Left || next.Right > starts.Right ||
			next == (Window{}) && high != 0 {
			return RankInterval{}, ErrWindow
		}
		starts = next
		if i&1 == 0 {
			base += prev.Left + prev.Right
		} else {
			base -= prev.Left + prev.Right
		}
		// The unknown tail contributes +/- (high+u). There are u
		// blocks with odd tail length starting on the minority side.
		width = min(w.Left, w.Right, low-high)
		prev = w
	}
	high := max(prev.Left, prev.Right)
	if len(windows)&1 == 0 {
		return RankInterval{base + high, base + high + width}, nil
	}
	return RankInterval{base - high - width, base - high}, nil
}
