package factorgrid

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// The oracle keeps every physical cell and recomputes each interval's
// product independently. It has no sparse lists, inverse maps or ID
// refinement, and counts incoming nonzeros from dense child matrices.
type frontierOracleNode struct {
	cols [][]int64
	base []int64
}

func frontierUnique(n int, key func(int) string) []int {
	seen := make(map[string]bool)
	var rep []int
	for i := range n {
		k := key(i)
		if !seen[k] {
			rep = append(rep, i)
			seen[k] = true
		}
	}
	return rep
}

func frontierDense(a, b []int64, m, d, w int) []int64 {
	y := make([]int64, m*w)
	for i := range m {
		for j := range w {
			for k := range d {
				y[i*w+j] += a[i*d+k] * b[k*w+j]
			}
		}
	}
	return y
}

func frontierOracle(a, b []int64, m, d, width int, mode MergeMode, opt MergeFrontierOptions) MergeFrontierStats {
	s := MergeFrontierStats{InputCells: uint64(d * width), OutputCells: uint64(m * width)}
	w := width
	if opt.Difference {
		w--
		s.Differences, s.Restores = uint64(d*w), uint64(m*w)
	}
	if opt.Shift != 0 {
		s.ShiftAdds = uint64((d - 1 + m) * w)
		if opt.Shift != 1 {
			s.ShiftProducts = uint64(w)
		}
	}
	x := make([][]int64, w)
	for j := range w {
		x[j] = make([]int64, d)
		for k := range d {
			if opt.Difference {
				x[j][k] = b[k*width+j+1] - b[k*width]
			} else {
				x[j][k] = b[k*width+j]
			}
		}
	}
	var rec func(int, int) frontierOracleNode
	rec = func(lo, hi int) frontierOracleNode {
		leaf, root := lo+1 == hi, lo == 0 && hi == d
		var l, r frontierOracleNode
		if !leaf {
			k := (lo + hi) / 2
			if mode == MergePrefix {
				k = hi - 1
			}
			l, r = rec(lo, k), rec(k, hi)
		}
		ids := frontierUnique(m, func(i int) string { return fmt.Sprint(a[i*d+lo : i*d+hi]) })
		// Direct left compilation orders restrictions lexicographically
		// by the unsigned bit pattern of each original coefficient.
		slices.SortFunc(ids, func(i, j int) int {
			for k := lo; k < hi; k++ {
				x, y := uint64(a[i*d+k]), uint64(a[j*d+k])
				if x < y {
					return -1
				}
				if x > y {
					return 1
				}
			}
			return 0
		})
		s.LeftClasses += uint64(len(ids))
		s.ColumnVisits += uint64(w)
		if opt.Difference {
			if leaf {
				for _, i := range ids {
					if c := a[i*d+lo]; c != 0 && c != 1 {
						s.BaseProducts++
					}
				}
			} else {
				s.BaseAdds += uint64(len(ids))
			}
		}
		if w == 0 {
			return frontierOracleNode{}
		}
		in := frontierUnique(w, func(j int) string {
			if opt.Columns == FrontierPhysical {
				return fmt.Sprint(j)
			}
			if leaf || opt.Columns == FrontierInputs {
				return fmt.Sprint(x[j][lo:hi])
			}
			return fmt.Sprintf("%v/%v", l.cols[j], r.cols[j])
		})
		s.RightInputs += uint64(len(in))
		z := frontierOracleNode{cols: make([][]int64, w), base: make([]int64, w)}
		for j := range w {
			col := make([]int64, m)
			for i := range m {
				for k := lo; k < hi; k++ {
					col[i] += (a[i*d+k] - opt.Shift) * x[j][k]
				}
			}
			z.cols[j] = col
			if opt.Center {
				freq := make(map[int64]int)
				for _, i := range ids {
					freq[col[i]]++
				}
				best := 0
				for _, i := range ids {
					if freq[col[i]] > best {
						best, z.base[j] = freq[col[i]], col[i]
					}
				}
			}
		}
		if leaf {
			s.LeafCells += uint64(len(ids) * len(in))
			if opt.Shift != 0 {
				s.ShiftSetup += uint64(len(ids))
			}
			for _, i := range ids {
				if c := a[i*d+lo] - opt.Shift; c != 0 && c != 1 {
					s.Products += uint64(len(in))
				}
			}
		}
		for _, j := range in {
			var inherited int64
			if !leaf {
				if opt.Center {
					s.CenterAdds++
					inherited = l.base[j] + r.base[j]
				}
				for _, i := range ids {
					x, y := l.cols[j][i]-l.base[j], r.cols[j][i]-r.base[j]
					if x != 0 {
						s.Transfers++
					}
					if y != 0 {
						s.Transfers++
					}
					if x != 0 && y != 0 {
						s.Meets++
						if x+y == 0 {
							s.Cancelled++
						}
					}
				}
			}
			if opt.Center && z.base[j] != inherited {
				s.Recenters += uint64(len(ids) + 1)
			}
		}
		out := in
		if !root && opt.Columns == FrontierValues {
			out = frontierUnique(w, func(j int) string { return fmt.Sprint(z.cols[j]) })
		}
		s.RightOutputs += uint64(len(out))
		for _, j := range out {
			for _, i := range ids {
				if z.cols[j][i] != z.base[j] {
					s.Nonzeros++
				}
			}
		}
		if root && opt.Center {
			for j, col := range z.cols {
				for _, x := range col {
					if x != z.base[j] {
						s.OutputAdds++
					}
				}
			}
		}
		return z
	}
	rec(0, d)
	return s
}

func checkFrontier(t *testing.T, a, x []int64, m, d, w int, mode MergeMode) {
	t.Helper()
	p, err := CompileMergeTwoSide(a, m, d, mode)
	if err != nil {
		t.Fatal(err)
	}
	want := frontierDense(a, x, m, d, w)
	for _, columns := range []MergeFrontierColumns{FrontierValues, FrontierInputs, FrontierPhysical} {
		for flags := range 8 {
			o := MergeFrontierOptions{Columns: columns, Difference: flags&1 != 0, Center: flags&2 != 0}
			if flags&4 != 0 {
				o.Shift = []int64{2, 1, -1 << 63, -3}[flags&3]
			}
			expect := frontierOracle(a, x, m, d, w, mode, o)
			y := make([]int64, len(want))
			s, err := p.Frontier(y, x, w, o)
			if err != nil || !slices.Equal(y, want) || s != expect {
				t.Fatalf("A=%v B=%v m=%d d=%d w=%d mode=%d opt=%+v err=%v\ngot %v %+v\nwant %v %+v",
					a, x, m, d, w, mode, o, err, y, s, want, expect)
			}
		}
	}
}

func TestMergeFrontierOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(311, 29))
	for k := range 24 {
		m, d, w := 1+rng.IntN(6), 1+rng.IntN(7), 1+rng.IntN(8)
		a, x := make([]int64, m*d), make([]int64, d*w)
		for _, v := range [][]int64{a, x} {
			for i := range v {
				v[i] = int64(rng.IntN(1+k%5) - k%3)
				if k%7 == 0 {
					v[i] = int64(rng.Uint64())
				}
			}
		}
		checkFrontier(t, a, x, m, d, w, MergeBalanced)
		checkFrontier(t, a, x, m, d, w, MergePrefix)
	}
	// Non-injective products at a leaf, repeated inputs, zero rows,
	// duplicate outputs, sign changes and wraparound in a sum.
	checkFrontier(t, []int64{2, -1, 2, -1, 0, 0, 4, 1},
		[]int64{0, -1 << 63, 0, 1, 2, 2, 2, -1, -1, 3}, 4, 2, 5, MergeBalanced)
	checkFrontier(t, []int64{0, 0, 0, 0}, []int64{-1 << 63, 1}, 2, 2, 1, MergePrefix)
	checkFrontier(t, []int64{1, 2, 3}, []int64{7, 8, 9}, 3, 1, 3, MergeBalanced)
}

func TestMergeFrontierCancellations(t *testing.T) {
	a := []int64{
		1, 1, 1, 1,
		1, 1, 1, -1,
		2, 2, -1, 2,
		2, 2, -1, 2,
	}
	x := []int64{
		1, 2, 3, 4, 5, 6,
		-1, -2, -3, -4, -5, -6,
		1, 1, 1, 2, 2, 2,
		2, 2, 2, 3, 3, 3,
	}
	checkFrontier(t, a, x, 4, 4, 6, MergeBalanced)
	p, err := CompileMergeTwoSide(a, 4, 4, MergeBalanced)
	if err != nil {
		t.Fatal(err)
	}
	y := make([]int64, 24)
	s, err := p.Frontier(y, x, 6, MergeFrontierOptions{})
	if err != nil || s.Cancelled == 0 || s.RightOutputs >= s.RightInputs {
		t.Fatal(s, err)
	}
	raw, err := p.Frontier(y, x, 6, MergeFrontierOptions{Columns: FrontierInputs})
	if err != nil || s.Transfers >= raw.Transfers {
		t.Fatal(s, raw, err)
	}
}

func TestMergeFrontierModes(t *testing.T) {
	// Equal frequencies must use the earliest left class, including
	// implicit zeros. Centering two translated columns must agree.
	for _, x := range []struct {
		a    int
		col  []frontierEntry
		want int64
	}{
		{4, []frontierEntry{{0, -7}, {2, -7}}, -7},
		{4, []frontierEntry{{1, -7}, {2, -7}}, 0},
		{4, []frontierEntry{{0, 6}, {1, -9}, {2, -9}, {3, 6}}, 6},
		{5, nil, 0},
	} {
		if got := frontierMode(x.col, x.a); got != x.want {
			t.Fatal(x, got)
		}
	}
	// Exercise the radix path and full-column re-centering.
	a, x := make([]int64, 33*2), make([]int64, 2*37)
	for i := range a {
		a[i] = int64(i%41) - 17
	}
	for i := range x {
		x[i] = int64(i%31) - 16
	}
	checkFrontier(t, a, x, 33, 2, 37, MergeBalanced)
}

func TestMergeFrontierTranslatedTies(t *testing.T) {
	// Both logical columns are (0,-1). The second column has a
	// different incoming base, and its residuals cross the wrap point.
	v := frontierEval{opt: MergeFrontierOptions{MaxOperations: 100}, sums: make([]int64, 2)}
	tab := frontierTable{
		id: []int{0, 1}, q: 2, base: []int64{0, 1<<63 - 1}, offset: []int{0, 1, 3},
		entries: []frontierEntry{{1, -(1<<63 - 1)}, {0, -1}, {1, -1 << 63}},
	}
	if err := v.center(&tab); err != nil {
		t.Fatal(err)
	}
	tab.refine()
	if tab.q != 1 || tab.id[1] != 0 || tab.base[0] != 0 || len(tab.entries) != 1 ||
		tab.row(1)[0] != (frontierEntry{0, -1}) {
		t.Fatal(tab)
	}
}

func TestMergeFrontierWorkWithoutArithmetic(t *testing.T) {
	p, err := CompileMergeTwoSide(make([]int64, 20), 5, 4, MergeBalanced)
	if err != nil {
		t.Fatal(err)
	}
	x, y := make([]int64, 32), make([]int64, 40)
	o := MergeFrontierOptions{Columns: FrontierPhysical, MaxOperations: 1}
	s, err := p.Frontier(y, x, 8, o)
	if err != nil || s.Operations() != 0 || s.Work() != 167 {
		t.Fatal(err, s)
	}
	o.MaxWork = 166
	y[0] = -8
	if _, err := p.Frontier(y, x, 8, o); err != ErrFrontierWork || y[0] != -8 {
		t.Fatal(err, y)
	}
}

func TestMergeFrontierLimitsAndOverlap(t *testing.T) {
	a := []int64{1, -2, 3, 2, 3, -2, 3, 2, 1}
	x := []int64{9, 8, 4, 3, 1, 7, 2, 5, 6}
	want := frontierDense(a, x, 3, 3, 3)
	tree, err := CompileMerge(a, 3, 3, MergeOptions{Mode: MergeIntervals})
	if err != nil {
		t.Fatal(err)
	}
	p, err := tree.TwoSide()
	if err != nil {
		t.Fatal(err)
	}
	clear(a)
	for _, o := range []MergeFrontierOptions{
		{}, {Center: true}, {Center: true, Difference: true, Shift: 2}, {Columns: FrontierPhysical},
	} {
		y := slices.Clone(x)
		ref, err := p.Frontier(y, y, 3, o)
		if err != nil || !slices.Equal(y, want) || ref.Operations() < 2 {
			t.Fatal(o, ref, err, y)
		}
		o.MaxOperations, o.MaxWork = ref.Operations(), ref.Work()
		part := append(slices.Clone(x), 0)
		s, err := p.Frontier(part[1:], part[:9], 3, o)
		if err != nil || ref != s || !slices.Equal(part[1:], want) {
			t.Fatal(s, err, part)
		}
		for _, limit := range []error{ErrFrontierOperations, ErrFrontierWork} {
			small := o
			if limit == ErrFrontierWork {
				small.MaxWork--
			} else {
				small.MaxOperations--
			}
			got := slices.Clone(x)
			bad, err := p.Frontier(got, got, 3, small)
			if err != limit || !errors.Is(err, ErrMergeLimit) || bad != (MergeFrontierStats{}) || !slices.Equal(got, x) {
				t.Fatal(limit, bad, err, got)
			}
		}
	}
	for _, o := range []MergeFrontierOptions{{MaxWork: uint64(twoSideLimit) + 1}, {Columns: 255}} {
		if _, err := p.Frontier(x, x, 3, o); err != ErrShape {
			t.Fatal(o, err)
		}
	}
	for _, w := range []int{-1, 0, 2, maxBandInt} {
		if _, err := p.Frontier(x, x, w, MergeFrontierOptions{}); err != ErrShape {
			t.Fatal(w, err)
		}
	}
	var nilPlan *MergeTwoSide
	if _, err := nilPlan.Frontier(nil, nil, 1, MergeFrontierOptions{}); err != ErrShape {
		t.Fatal(err)
	}
}
