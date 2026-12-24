package corner

import "math"

// Incidence counts positive-length interval intersections and two
// subsets of them, summed over all row/column pairs. At equal starts
// the left interval starts first. Left counts the first start of a
// right interval in each left interval for each column. Right counts
// the reverse direction, excluding starts exactly at the left endpoint.
// Counts saturate at MaxUint64.
type Incidence struct {
	Overlaps, Left, Right uint64
}

// RankBounds brackets the number of mixed products in StarPlan. Each
// direction describes a matching, and the two sets of centers together
// cover all edges. The two bounds can differ by a factor of two.
func (s Incidence) RankBounds() (lower, upper uint64) {
	upper = s.Overlaps
	if math.MaxUint64-s.Left >= s.Right {
		upper = min(upper, s.Left+s.Right)
	}
	return max(s.Left, s.Right), upper
}

type suffixes []int

func (s suffixes) add(i, delta int) {
	for i != 0 {
		s[i-1] += delta
		i &= i - 1
	}
}
func (s suffixes) after(i int) (n int) {
	for i++; i <= len(s); i += i & -i {
		n += s[i-1]
	}
	return
}

// At each opening of y, maintain x intervals still live. The suffix
// following this owner's previous query is exactly the subset for
// which the opening is the first of that owner inside the x interval.
func startsInside(x []level, ends []int, y []level, ties bool, last []int, tree suffixes, total *uint64) uint64 {
	lo, hi := 0, 0
	var first uint64
	for i := range y {
		t := y[i].from
		for hi < len(x) && (x[hi].from < t || ties && x[hi].from == t) {
			hi++
			tree.add(hi, 1)
		}
		for lo < len(ends) && x[ends[lo]].to <= t {
			tree.add(ends[lo]+1, -1)
			lo++
		}
		*total = addCount(*total, hi-lo)
		prev := last[y[i].owner]
		if prev == 0 {
			first = addCount(first, hi-lo)
		} else if hi > prev && hi > lo {
			first = addCount(first, tree.after(prev))
		}
		last[y[i].owner] = hi
	}
	return first
}

// CountIncidence visits no individual overlaps and stores no output.
// For z input changes it costs O(z log(z+1)+m+n) time and O(z+m+n)
// temporary words, independently of the length of the inner dimension.
func CountIncidence(a, b *Matrix) (Incidence, error) {
	if err := compatible(a, b); err != nil {
		return Incidence{}, err
	}
	var s Incidence
	if len(a.data) == 0 || len(b.data) == 0 {
		return s, nil
	}
	x, xe := levels(timeOrder(a.data, a.n), a.m, a.n)
	y, ye := levels(b.data, b.n, a.n)
	last := make([]int, max(a.m, b.n))
	tree := make(suffixes, max(len(x), len(y)))
	return incidence(x, xe, y, ye, last, tree), nil
}

func incidence(x []level, xe []int, y []level, ye []int, last []int, tree suffixes) (s Incidence) {
	s.Left = startsInside(x, xe, y, true, last, tree[:len(x)], &s.Overlaps)
	clear(last)
	clear(tree)
	s.Right = startsInside(y, ye, x, false, last, tree[:len(y)], &s.Overlaps)
	return s
}
