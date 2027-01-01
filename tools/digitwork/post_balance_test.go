package digitwork

import (
	"sort"
	"testing"
)

// w is sorted. Match extremes, then match the smallest pair sum to
// the largest remaining middle weight, and so on.
func postBalancePeak(w []int) int {
	n := len(w) / 3
	pairs := make([]int, n)
	for i := range pairs {
		pairs[i] = w[i] + w[len(w)-1-i]
	}
	sort.Ints(pairs)
	peak := pairs[0] + w[2*n-1]
	for i, pair := range pairs {
		peak = max(peak, pair+w[2*n-1-i])
	}
	return peak
}

// An independent reference for weights in [0,6]. Every partition has a
// triple containing a heaviest row. Try every pair of available partners
// for that row, with no restriction on the thirds they come from.
type postBalanceCounts [7]uint8

func postBalanceExact(counts postBalanceCounts, memo map[postBalanceCounts]int) int {
	if v, ok := memo[counts]; ok {
		return v
	}
	h := len(counts) - 1
	for h >= 0 && counts[h] == 0 {
		h--
	}
	if h < 0 {
		return 0
	}
	counts[h]--
	best := 3*h + 1
	for i := 0; i <= h; i++ {
		if counts[i] == 0 {
			continue
		}
		counts[i]--
		for j := i; j <= h; j++ {
			if counts[j] == 0 {
				continue
			}
			counts[j]--
			best = min(best, max(h+i+j, postBalanceExact(counts, memo)))
			counts[j]++
		}
		counts[i]++
	}
	counts[h]++
	memo[counts] = best
	return best
}

func TestPostBalanceAdditiveBound(t *testing.T) {
	memo := make(map[postBalanceCounts]int)
	total, tight := 0, 0
	var enumerate func([]int, int, int, postBalanceCounts)
	enumerate = func(w []int, at, start int, counts postBalanceCounts) {
		if at < len(w) {
			for x := start; x < len(counts); x++ {
				w[at] = x
				counts[x]++
				enumerate(w, at+1, x, counts)
				counts[x]--
			}
			return
		}
		total++
		h := postBalancePeak(w)
		f := postBalanceExact(counts, memo)
		width := w[len(w)-1] - w[0]
		if f > h || 3*(h-f) > width {
			t.Fatalf("w=%v peak=%d optimum=%d width=%d", w, h, f, width)
		}
		if width > 0 && 3*(h-f) == width {
			tight++
		}
	}
	for n := 1; n <= 6; n++ {
		enumerate(make([]int, 3*n), 0, 0, postBalanceCounts{})
	}
	if total != 213_437 || tight != 1_415 {
		t.Fatalf("checked %d multisets, %d tight with positive width", total, tight)
	}
}

func TestPostBalanceTightExamples(t *testing.T) {
	for _, tc := range []struct {
		w             []int
		peak, optimum int
	}{
		{[]int{0, 0, 1, 1, 1, 3}, 4, 3}, // (0,0,3) and (1,1,1)
		{[]int{0, 2, 2, 2, 3, 3}, 7, 6}, // (0,3,3) and (2,2,2)
	} {
		var counts postBalanceCounts
		for _, x := range tc.w {
			counts[x]++
		}
		h := postBalancePeak(tc.w)
		f := postBalanceExact(counts, make(map[postBalanceCounts]int))
		if h != tc.peak || f != tc.optimum {
			t.Fatalf("w=%v peak=%d optimum=%d", tc.w, h, f)
		}
	}
}
