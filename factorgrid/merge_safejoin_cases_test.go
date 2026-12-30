package factorgrid

import (
	"math/big"
	"math/bits"
	"slices"
	"testing"
)

func safeTestRead(s string) MergeHierarchy {
	var h MergeHierarchy
	var arities []int
	for _, r := range s {
		switch r {
		case '(':
			arities = append(arities, 0)
			continue
		case ')':
			i := len(arities) - 1
			if arities[i] < 2 {
				panic("unary test node")
			}
			h = append(h, arities[i])
			arities = arities[:i]
		case '.':
			h = append(h, 0)
		default:
			panic("bad test notation")
		}
		if len(arities) > 0 {
			arities[len(arities)-1]++
		}
	}
	if len(arities) != 0 {
		panic("unclosed test notation")
	}
	return h
}

func TestMergeSafeJoinExamples(t *testing.T) {
	for _, tc := range []struct {
		start, want        string
		d, cover, p, bound int
	}{
		// A high-arity root can group multiple low children at one slot.
		{"(.(..).)", "((.(..)).)", 4, 2, 3, 3},
		// Blind regrouping would increase the forward ratio to 9/2.
		{"(.(..).((..).).)", "(.(..).((..).).)", 8, 3, 4, 5},
		// The height stays 4, but the exact score drops from 9/2 to 4.
		{"((((..).(..))(.(..))).)", "(((..).(..))((.(..)).))", 9, 4, 4, 4},
		{"(.(.(((..).).)))", "((..)(((..).).))", 6, 3, 4, 4},
		{"(.(.(.(..).).).)", "((.(.(.(..).)))(..))", 8, 4, 6, 6},
	} {
		h := safeTestRead(tc.start)
		out, z, e := PlanSafeMergeJoin(tc.d, h)
		if e != nil || z.Cover != tc.cover || z.Height != tc.p || z.ForwardBound != tc.bound ||
			!slices.Equal(out, safeTestRead(tc.want)) {
			t.Fatalf("%+v: got %v %+v %v", tc, out, z, e)
		}
	}
}

func safeTestComb(a, b int) MergeHierarchy {
	// Start with a pair, attach a-1 right leaves, then b-1 left leaves.
	u := make(MergeHierarchy, b-1)
	u = append(u, 0, 0, 2)
	for i := 1; i < a; i++ {
		u = append(u, 0, 2)
	}
	for i := 1; i < b; i++ {
		u = append(u, 2)
	}
	return u
}

func TestMergeSafeJoinIntegerCrossover(t *testing.T) {
	// Original P=16 with a 69/4 forward ratio. The replacement has
	// P=17 and is nevertheless strictly better, preserving cover 13.
	h := MergeHierarchy{0}
	for _, i := range []int{2, 5, 8, 11} {
		h = append(h, safeTestComb(i+1, 14-i)...)
		h = append(h, 0)
	}
	h = append(h, 9)
	_, z, e := PlanSafeMergeJoin(65, h)
	if e != nil || !z.Changed || z.Height != 17 || z.BeforeHeight != 16 || z.ForwardBound != 17 ||
		z.BeforeCover != 13 || z.Cover != 13 || z.Splits != 64 || z.BeforeSplits != 176 {
		t.Fatal(z, e)
	}
}

func safeTestMirror(h MergeHierarchy) MergeHierarchy {
	out := make(MergeHierarchy, 0, len(h))
	i := len(h)
	var walk func()
	walk = func() {
		i--
		m := h[i]
		for j := 0; j < m; j++ {
			walk()
		}
		out = append(out, m)
	}
	walk()
	return out
}

// Build a one-sided deficit 2^-k or 1-2^-k. With an equally tall
// last child the new deficit is delta/2. With a taller last child
// the new deficit is (1+delta)/2.
func safeTestEndpoint(k int, nearOne bool) (MergeHierarchy, int) {
	h, p := MergeHierarchy{0, 0, 2}, 1
	for j := 0; j < k; j++ {
		height := p
		if nearOne && j > 0 {
			height++
		}
		h = append(h, 0)
		h = append(h, safeTestComb(height, 1)...)
		h = append(h, 3)
		p = height + 1
	}
	return h, p
}

func TestMergeSafeJoinLongFractions(t *testing.T) {
	const k = 128
	for _, j := range []int{k - 1, k, k + 1} {
		left, p := safeTestEndpoint(k, true)
		right, q := safeTestEndpoint(j, false)
		for q < p {
			right = append(right, 0, 2)
			q++
		}
		h := append(left, 0)
		h = append(h, safeTestMirror(right)...)
		h = append(h, 3)
		x, e := indexSafeJoin(h, &MergeSafeJoinStats{})
		if e != nil {
			t.Fatal(e)
		}
		first := x[len(x)-1].first
		a := x.deficit(h, x.whole(first), false)
		b := x.deficit(h, x.whole(int32(len(x)-2)), true)
		// Test the rational values without assuming fraction reduction.
		var v, u big.Int
		if v.Lsh(u.Sub(a.d, a.n), k).Cmp(a.d) != 0 ||
			v.Lsh(b.n, uint(j)).Cmp(b.d) != 0 || x.aboveNext(h) != (j > k) {
			t.Fatal(j, a, b)
		}
	}
}

func TestMergeSafeJoinEndpointOrder(t *testing.T) {
	// Both corrections round to one in float64. The endpoint with
	// the smaller deficit must be the unique shallow child.
	for _, k := range []int{79, 81} {
		left, p := safeTestEndpoint(80, false)
		right, q := safeTestEndpoint(k, false)
		for p < q {
			left = append(left, 0, 2)
			p++
		}
		for q < p {
			right = append(right, 0, 2)
			q++
		}
		h := append(left, 0)
		h = append(h, safeTestMirror(right)...)
		h = append(h, 3)
		x, e := indexSafeJoin(h, &MergeSafeJoinStats{})
		if e != nil {
			t.Fatal(e)
		}
		first := x[len(x)-1].first
		parts := []safeJoinPart{x.whole(first), x.whole(x[first].next), x.whole(int32(len(h) - 2))}
		steps, height, ceil := x.connector(h, parts)
		want := []int{0, 0, 2}
		if k == 81 {
			want = []int{0, 1, 1}
		}
		if height != p+2 || ceil != p+3 || !slices.Equal(steps, want) {
			t.Fatal(k, p, height, ceil, steps)
		}
	}
}

func TestMergeSafeJoinDeepComb(t *testing.T) {
	const d = 65537
	h := make(MergeHierarchy, 2*d-1)
	k := len(h) - 1
	for n := d; n >= 2; n-- {
		h[k] = 2
		k--
		if n%2 == 0 {
			k--
		}
	}
	out, z, e := PlanSafeMergeJoin(d, h)
	if e != nil || !z.Changed || z.BeforeHeight != d-1 || z.Splits != d-1 || z.Width != 2 || len(out) != len(h) ||
		z.Height > z.BeforeCover+bits.Len(uint(z.BeforeCover-1)) || z.Cover > z.BeforeCover {
		t.Fatal(z, e)
	}
}

func TestMergeSafeJoinInvalid(t *testing.T) {
	for _, tc := range []struct {
		d int
		h MergeHierarchy
	}{
		{-1, nil}, {0, MergeHierarchy{0}}, {1, nil}, {1, MergeHierarchy{1}},
		{2, MergeHierarchy{0, 0}}, {2, MergeHierarchy{0, 2, 0}},
		{2, MergeHierarchy{0, 0, -2}}, {2, MergeHierarchy{0, 0, 3}},
		{linearMax + 1, nil},
	} {
		if _, _, e := PlanSafeMergeJoin(tc.d, tc.h); e != ErrShape {
			t.Fatal(tc, e)
		}
	}
	m := 2
	for uint64(m)*uint64(m) <= uint64(linearMax) {
		m++
	}
	wide := make(MergeHierarchy, m+1)
	wide[m] = m
	if _, _, e := PlanSafeMergeJoin(m, wide); e != ErrMergeLimit {
		t.Fatal(e)
	}
	for d := 0; d <= 1; d++ {
		h := make(MergeHierarchy, d)
		out, z, e := PlanSafeMergeJoin(d, h)
		if e != nil || z.Cover != 1 || z.BeforeCover != 1 || z.ForwardBound != 0 || z.Pieces != d ||
			!slices.Equal(h, out) || (d == 1 && &out[0] == &h[0]) {
			t.Fatal(d, out, z, e)
		}
	}
}
