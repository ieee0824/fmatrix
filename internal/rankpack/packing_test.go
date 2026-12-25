package rankpack

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// A group is a subset of the ground set. Its sorted order is implicit.
// This predicate has no scan direction or rule for choosing a group.
func legalSubset(d [][]int, group uint) bool {
	head := bits.TrailingZeros(group)
	if bits.OnesCount(group) != len(d[head])+1 {
		return false
	}
	for _, bound := range d[head] {
		group &= group - 1
		if bits.TrailingZeros(group) > bound {
			return false
		}
	}
	return true
}

// Enumerate all unordered collections of disjoint legal subsets. For every
// collection of q groups, a single prefix of Pack must meet *all* the
// threshold inequalities. The last threshold also tests total consumption.
func checkAllPackings(t *testing.T, d [][]int) [][]int {
	n := len(d)
	groups := Pack(d)
	type masks struct{ heads, used uint }
	prefix := make([]masks, len(groups)+1)
	lastHead := n
	for i, group := range groups {
		if len(group) == 0 || group[0] >= lastHead {
			t.Fatalf("bad head order: d=%v got=%v", d, groups)
		}
		lastHead = group[0]
		var m uint
		for j, x := range group {
			if x < 0 || x >= n || j > 0 && x <= group[j-1] {
				t.Fatalf("bad point order: d=%v got=%v", d, groups)
			}
			m |= 1 << x
		}
		if !legalSubset(d, m) || prefix[i].used&m != 0 {
			t.Fatalf("illegal packing: d=%v got=%v", d, groups)
		}
		prefix[i+1] = masks{prefix[i].heads | 1<<lastHead, prefix[i].used | m}
	}
	var candidates []uint
	for m := uint(1); m < 1<<n; m++ {
		if legalSubset(d, m) {
			candidates = append(candidates, m)
		}
	}
	var visit func(int, masks, []uint)
	visit = func(q int, other masks, remaining []uint) {
		if q > len(groups) {
			t.Fatalf("missed %d groups: d=%v got=%v witness=%b", q, d, groups, other)
		}
		for x := 0; x < n; x++ {
			low := uint(2)<<x - 1
			if bits.OnesCount(prefix[q].heads&low) > bits.OnesCount(other.heads&low) ||
				bits.OnesCount(prefix[q].used&low) > bits.OnesCount(other.used&low) {
				t.Fatalf("dominance at q=%d x=%d: d=%v got=%v witness=%b", q, x, d, groups, other)
			}
		}
		for i, m := range remaining {
			if m&other.used == 0 {
				visit(q+1, masks{other.heads | (m & -m), other.used | m}, remaining[i+1:])
			}
		}
	}
	visit(0, masks{}, candidates)
	return groups
}

func TestPackAllDeadlines(t *testing.T) {
	checkAllPackings(t, nil)
	// For each n <= 6, cover all lengths 0..2 (including singletons)
	// and all deadlines 0..n-1, even those that make a group impossible.
	var fixed, variable int
	for n := 1; n <= 6; n++ {
		d := make([][]int, n)
		for i := range d {
			d[i] = make([]int, 2)
		}
		var fill func(int, int)
		fill = func(i, j int) {
			if i == n {
				if len(d[0]) == len(d[n-1]) {
					fixed++
				} else {
					variable++
				}
				checkAllPackings(t, d)
				return
			}
			// End this row, or append one entry.
			d[i] = d[i][:j]
			fill(i+1, 0)
			if j == 2 || i > 0 && j == len(d[i-1]) {
				return
			}
			lo := 0
			if j > 0 {
				lo = d[i][j-1]
			}
			if i > 0 {
				lo = max(lo, d[i-1][j])
			}
			d[i] = d[i][:j+1]
			for x := lo; x < n; x++ {
				d[i][j] = x
				fill(i, j+1)
			}
		}
		fill(0, 0)
	}
	if fixed != 67466 || variable != 180412 {
		t.Fatalf("incomplete enumeration: fixed=%d variable=%d", fixed, variable)
	}
}

func TestPackWideDeadlines(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x6e578a16, 0x2148cd94))
	for trial := 0; trial < 1024; trial++ {
		n := 8 + rng.IntN(4)
		d := make([][]int, n)
		width := 3 + rng.IntN(4)
		for i := range d {
			if trial%2 != 0 && i > 0 && width > 0 && rng.IntN(4) == 0 {
				width--
			}
			d[i] = make([]int, width)
			for j := range d[i] {
				bound := min(n-1, i+j+rng.IntN(5))
				if j > 0 {
					bound = max(bound, d[i][j-1])
				}
				if i > 0 {
					bound = max(bound, d[i-1][j])
				}
				d[i][j] = bound
			}
		}
		checkAllPackings(t, d)
	}
}

// Convert absolute positions to an explicit table by a direct scan,
// doing the sums at 64 bits even near the uint32 boundary.
func checkDistances(t *testing.T, points, limits []uint32) {
	d := make([][]int, len(points))
	for a, p := range points {
		d[a] = make([]int, len(limits))
		for j, limit := range limits {
			end := uint64(p) + uint64(limit)
			for i, x := range points {
				if uint64(x) <= end {
					d[a][j] = i
				}
			}
		}
	}
	want := checkAllPackings(t, d)
	got := PackDistances(points, limits)
	if !slices.EqualFunc(got, want, slices.Equal[[]int]) {
		t.Fatalf("points=%v limits=%v got=%v want=%v", points, limits, got, want)
	}
}

func TestPackDistancesAll(t *testing.T) {
	// 256 subsets of [0,7] times 165 nondecreasing limit lists of
	// lengths 0..3 over the same universe, including repeated limits.
	for mask := 0; mask < 256; mask++ {
		var points []uint32
		for x := range 8 {
			if mask&(1<<x) != 0 {
				points = append(points, uint32(x))
			}
		}
		checkDistances(t, points, nil)
		for a := uint32(0); a < 8; a++ {
			checkDistances(t, points, []uint32{a})
			for b := a; b < 8; b++ {
				checkDistances(t, points, []uint32{a, b})
				for c := b; c < 8; c++ {
					checkDistances(t, points, []uint32{a, b, c})
				}
			}
		}
	}
}

func TestPackDistancesEdges(t *testing.T) {
	const top = ^uint32(0)
	checkDistances(t, []uint32{}, []uint32{})
	checkDistances(t, []uint32{0, 1, top - 2, top - 1, top}, []uint32{1, top})
	checkDistances(t, []uint32{top - 8, top - 7, top - 4, top - 2, top}, []uint32{2, 7})
	// A consecutive-only packing gets just one of the two groups.
	checkDistances(t, []uint32{0, 1, 2, 3, 4, 5, 6, 7, 130, 194, 195, 196, 197, 256, 257, 258},
		[]uint32{63, 127, 127, 255, 255, 255, 255})
}

func TestPackInvalid(t *testing.T) {
	for _, d := range [][][]int{
		{{-1}},             // below the first index
		{{1}},              // beyond the last index
		{{2, 1}, {2}, {2}}, // decreasing within a row
		{{1}, {2, 2}, {2}}, // increasing row length
		{{2, 2}, {1}, {2}}, // decreasing deadline for a common rank
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("accepted invalid deadlines %v", d)
				}
			}()
			Pack(d)
		}()
	}
	for _, in := range []struct{ points, limits []uint32 }{
		{[]uint32{1, 1}, []uint32{2}},
		{[]uint32{2, 1}, []uint32{1}},
		{[]uint32{0, 1, 2}, []uint32{2, 1}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("accepted invalid distance input %v", in)
				}
			}()
			PackDistances(in.points, in.limits)
		}()
	}
}
