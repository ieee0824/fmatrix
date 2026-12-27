// Package pascaltable minimizes the size of a shared table of subset
// sums for an ordered list of all k-subsets of n columns. Only storage
// and the number of signed contiguous reads enter this cost model.
package pascaltable

import "sort"

// Point represents a complete downward-closed family of shapes. For a
// canonical shape (i,j), 1 <= i <= j, it contains exactly j <= End[i].
// Zero means the row is empty. End[0] is reserved for singleton rows.
// Words counts the nonempty shared table; one word holds four lane sums.
type Point struct {
	Runs, Words uint64
	End         [32]uint8
}

var binom = func() (c [64][64]uint64) {
	for n := range 64 {
		c[n][0], c[n][n] = 1, 1
		for k := 1; k < n; k++ {
			c[n][k] = c[n-1][k-1] + c[n-1][k]
		}
	}
	return
}()

func choose(n, k int) uint64 {
	if k < 0 || k > n {
		return 0
	}
	return binom[n][k]
}

// Both orientations occur unless this is a diagonal cell. All
// multiplicities count nodes, including repeated occurrences of a shape.
func occurrences(n, k, i, j int) uint64 {
	v := choose(n-i-j, k-i)
	if i != j {
		v += choose(n-i-j, k-j)
	}
	return v
}

// Merge two nondominated lists. Runs increase and Words strictly
// decrease. At equal counts prefer a smaller table, then the first list.
func merge(a, b []Point) []Point {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	out := make([]Point, 0, len(a)+len(b))
	for len(a)+len(b) > 0 {
		var p Point
		if len(b) == 0 || len(a) > 0 && (a[0].Runs < b[0].Runs ||
			(a[0].Runs == b[0].Runs && a[0].Words <= b[0].Words)) {
			p, a = a[0], a[1:]
		} else {
			p, b = b[0], b[1:]
		}
		if len(out) == 0 || p.Words < out[len(out)-1].Words {
			out = append(out, p)
		}
	}
	return out
}

// Frontier returns every nondominated (runs,words) pair with runs <=
// limit, retaining one construction for each pair. Returns nil on an
// invalid shape or limit. Complements reverse the order and flip the
// constant, so the same curve applies to k and n-k. Counts are exact for
// n <= 63. The sparse frontier avoids allocating limit entries up front.
// Its worst-case work is still proportional to the numeric run budget.
func Frontier(n, k int, limit uint64) []Point {
	if n < 1 || n > 63 || k < 0 || k > n || limit == 0 {
		return nil
	}
	a := min(k, n-k)
	b := n - a
	prev := make([][]Point, b+1)
	prev[b] = []Point{{Runs: 1, Words: 1}}
	if a == 0 {
		return prev[b]
	}
	for i := 1; i <= a; i++ {
		next := make([][]Point, b+1)
		var parents []Point
		var cuts uint64
		for z := b; z >= 0; z-- {
			// A transition may start at any preceding endpoint w >= z.
			// In particular, an empty row z=0 can follow w=i-1.
			parents = merge(parents, prev[z])
			if z != 0 && z < i {
				continue
			}
			price := choose(i+z-1, i)
			if cuts >= limit {
				break
			}
			size := sort.Search(len(parents), func(j int) bool { return parents[j].Runs > limit-cuts })
			if size > 0 {
				row := make([]Point, size)
				for j, p := range parents[:size] {
					p.Words += price
					p.Runs += cuts
					p.End[i] = uint8(z)
					row[j] = p
				}
				next[z] = row
			}
			if z > 0 {
				cuts += occurrences(n, a, i, z)
			}
		}
		prev = next
	}
	var curve []Point
	for z := b; z >= 0; z-- {
		curve = merge(curve, prev[z])
	}
	return curve
}

// At returns the smallest table within a requested budget on this
// (possibly truncated) curve. A zero result means no point fits.
func At(curve []Point, limit uint64) Point {
	i := sort.Search(len(curve), func(i int) bool { return curve[i].Runs > limit })
	if i == 0 {
		return Point{}
	}
	return curve[i-1]
}

// check verifies a proposed witness before the caller supplies storage.
func check(n, k int, p Point) bool {
	if n < 1 || n > 63 || k < 0 || k > n || p.End[0] != 0 {
		return false
	}
	a := min(k, n-k)
	b := n - a
	bound := b
	words, runs := uint64(1), uint64(1)
	for i := 1; i < len(p.End); i++ {
		z := int(p.End[i])
		if z > bound || z != 0 && (i > a || z < i) {
			return false
		}
		if i > a {
			continue
		}
		words += choose(i+z-1, i)
		for j := max(z+1, i); j <= b; j++ {
			runs += occurrences(n, a, i, j)
		}
		bound = z
	}
	return words == p.Words && runs == p.Runs
}
