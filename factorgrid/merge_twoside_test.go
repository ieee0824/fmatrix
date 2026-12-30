package factorgrid

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// The oracle never uses the implementation's class IDs, queue,
// representative columns, or compressed patches. It multiplies each
// physical interval independently and enumerates every possible cut.
type twoSideOracleCost struct {
	products, adds, base, diffs, corrections uint64
	cuts                                     int
}

func (s twoSideOracleCost) total() uint64 {
	return s.products + s.adds + s.base + s.diffs + s.corrections
}

type twoSideOracleNode struct {
	cols    [][]int64
	choices []twoSideOracleCost // the direct table is always first
}

func twoSideOracle(a, b []int64, m, d, w int, mode MergeMode, opt MergeTwoSideOptions) ([]int64, twoSideOracleCost) {
	var visit func(int, int) twoSideOracleNode
	visit = func(lo, hi int) twoSideOracleNode {
		leaf := hi-lo == 1
		var l, r twoSideOracleNode
		if !leaf {
			k := (lo + hi) / 2
			if mode == MergePrefix {
				k = hi - 1
			}
			l, r = visit(lo, k), visit(k, hi)
		}
		v := twoSideOracleNode{cols: make([][]int64, w)}
		inputs := make(map[string]bool)
		for j := range w {
			v.cols[j] = make([]int64, m)
			key := ""
			for k := lo; k < hi; k++ {
				if leaf || opt.Raw {
					key += fmt.Sprintf("/%d", b[k*w+j])
				}
				for i := range m {
					v.cols[j][i] += a[i*d+k] * b[k*w+j]
				}
			}
			if !leaf && !opt.Raw {
				key = fmt.Sprintf("%v/%v", l.cols[j], r.cols[j])
			}
			inputs[key] = true
		}

		full := twoSideOracleCost{cuts: 1}
		rows := make(map[string]bool)
		for i := range m {
			key := fmt.Sprint(a[i*d+lo : i*d+hi])
			first := !rows[key]
			rows[key] = true
			if first && leaf && a[i*d+lo] != 0 && a[i*d+lo] != 1 {
				full.products += uint64(len(inputs))
			}
			if lo == 0 && hi == d {
				continue
			}
			freq := make(map[int64]int)
			largest := 0
			for j := range w {
				x := v.cols[j][i]
				freq[x]++
				largest = max(largest, freq[x])
			}
			full.corrections += uint64(w - largest)
			if first {
				full.diffs += uint64(len(freq) - 1)
			}
		}
		if !leaf {
			x, y := l.choices[0], r.choices[0]
			full.products = x.products + y.products
			full.adds = x.adds + y.adds + uint64(len(rows)*len(inputs))
		}
		v.choices = append(v.choices, full)
		if !leaf && !opt.Full {
			for _, x := range l.choices {
				for _, y := range r.choices {
					v.choices = append(v.choices, twoSideOracleCost{
						products:    x.products + y.products,
						adds:        x.adds + y.adds,
						base:        x.base + y.base + uint64(len(rows)),
						diffs:       x.diffs + y.diffs,
						corrections: x.corrections + y.corrections,
						cuts:        x.cuts + y.cuts,
					})
				}
			}
		}
		return v
	}
	root := visit(0, d)
	out := make([]int64, m*w)
	for j, col := range root.cols {
		for i, v := range col {
			out[i*w+j] = v
		}
	}
	best := root.choices[0]
	for _, c := range root.choices {
		if c.total() < best.total() {
			best = c
		}
	}
	return out, best
}

func checkTwoSide(t *testing.T, a, b []int64, m, d, w int, mode MergeMode) {
	t.Helper()
	p, err := CompileMergeTwoSide(a, m, d, mode)
	if err != nil || p.Rows() != m || p.Cols() != d {
		t.Fatalf("compile %dx%d: %v", m, d, err)
	}
	var rawFull, valueFull uint64
	for _, opt := range []MergeTwoSideOptions{{Raw: true, Full: true}, {Full: true}, {Raw: true}, {}} {
		want, best := twoSideOracle(a, b, m, d, w, mode, opt)
		got := make([]int64, m*w)
		s, err := p.Evaluate(got, b, w, opt)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("A=%v B=%v mode=%v opt=%+v: %v got %v want %v", a, b, mode, opt, err, got, want)
		}
		if s.SelectedOperations() != best.total() || s.Products != best.products ||
			s.TableAdds != best.adds+s.DiscardedAdds || s.BaseAdds != best.base ||
			s.Differences != best.diffs || s.Corrections != best.corrections || s.Cuts != best.cuts ||
			s.Products+s.TableAdds > best.total() || s.Operations() > 2*best.total() ||
			uint64(s.Cells) > s.Products+s.TableAdds+uint64(2*d*w) ||
			s.Tables+s.Blocked-s.Resumed != 2*d-1 {
			t.Fatalf("A=%v B=%v mode=%v opt=%+v: stats %+v, oracle %+v", a, b, mode, opt, s, best)
		}
		if opt.Full {
			if s.Tables != 2*d-1 || s.DiscardedAdds != 0 || s.Blocked != 0 || s.Cuts != 1 {
				t.Fatal(s)
			}
			if opt.Raw {
				rawFull = s.Operations()
			} else {
				valueFull = s.Operations()
			}
		} else if (opt.Raw && s.SelectedOperations() > rawFull) || (!opt.Raw && s.SelectedOperations() > valueFull) {
			t.Fatal("selected cost exceeds direct table", s)
		}
	}
	if valueFull > rawFull {
		t.Fatalf("reclassification increased table cost: %d > %d", valueFull, rawFull)
	}
}

func TestMergeTwoSideOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(194, 4369))
	for trial := range 90 {
		m, d, w := 1+rng.IntN(6), 1+rng.IntN(8), 1+rng.IntN(7)
		a, b := make([]int64, m*d), make([]int64, d*w)
		for _, v := range [][]int64{a, b} {
			for i := range v {
				v[i] = int64(rng.IntN(1+trial%6)) - int64(trial%3)
				if trial%11 == 0 {
					v[i] = int64(rng.Uint64())
				}
			}
		}
		checkTwoSide(t, a, b, m, d, w, MergeBalanced)
		checkTwoSide(t, a, b, m, d, w, MergePrefix)
	}
	// Neither signed order nor exact integer arithmetic over Z
	// suffices for the value classes here: 2 * MinInt64 wraps to 0.
	checkTwoSide(t, []int64{2, 1, 2, -3}, []int64{0, -1 << 63, 5, 7, 7, 7}, 2, 2, 3, MergeBalanced)
	// Cross the small-array radix threshold on both axes.
	a, b := make([]int64, 33*3), make([]int64, 3*41)
	for i := range a {
		a[i] = int64(i%37) - 19
	}
	for j := range b {
		b[j] = int64(j%31) - 15
	}
	checkTwoSide(t, a, b, 33, 3, 41, MergeBalanced)
}

func TestMergeTwoSideResume(t *testing.T) {
	a := []int64{1, 2, 2, 1, 1, 1, 1, 2, 1, 1, 2, 1}
	b := []int64{
		1, 1, 2, 2,
		2, 2, 1, 1,
		2, 1, 1, 1,
		2, 2, 2, 2,
		1, 1, 1, 1,
		1, 2, 1, 1,
	}
	checkTwoSide(t, a, b, 2, 6, 4, MergeBalanced)
	p, err := CompileMergeTwoSide(a, 2, 6, MergeBalanced)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.Evaluate(make([]int64, 8), b, 4, MergeTwoSideOptions{})
	if err != nil || s.Operations() != 31 || s.Blocked != 1 || s.Resumed != 1 || s.Cuts != 1 {
		t.Fatalf("resume: %+v %v", s, err)
	}
}

func TestMergeTwoSideCorrections(t *testing.T) {
	a := []int64{
		2, 1, 2, 3, 2,
		2, 1, 2, 3, 2,
		3, 2, 1, 2, 1,
		2, 2, 2, 2, 2,
	}
	b := []int64{
		2, 1, 1, 1, 1, 1, 1, 1,
		1, 1, 2, 1, 1, 1, 1, 1,
		1, 2, 1, 1, 1, 1, 2, 1,
		1, 1, 1, 1, 1, 1, 2, 2,
		1, 1, 1, 1, 2, 1, 1, 1,
	}
	checkTwoSide(t, a, b, 4, 5, 8, MergeBalanced)
	p, err := CompileMergeTwoSide(a, 4, 5, MergeBalanced)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.Evaluate(make([]int64, 32), b, 8, MergeTwoSideOptions{})
	if err != nil || s.SelectedOperations() != 64 || s.Operations() != 97 ||
		s.Cuts != 5 || s.Products != 14 || s.BaseAdds != 12 || s.Differences != 10 ||
		s.Corrections != 28 || s.DiscardedAdds != 33 {
		t.Fatal(s, err)
	}
}

func TestMergeTwoSideImported(t *testing.T) {
	a := []int64{1, -2, 4, 1, 1, -2, 4, 1, 1, -2, 3, 1, 1, 1, 3, 1}
	b := []int64{1, 1, 3, 7, 2, 0, 1, 4, 2, 4, 4, 7}
	for _, mode := range []MergeMode{MergeBalanced, MergePrefix, MergeIntervals, MergeGreedy} {
		tree, err := CompileMerge(a, 4, 4, MergeOptions{Mode: mode})
		if err != nil {
			t.Fatal(err)
		}
		p, err := tree.TwoSide()
		if err != nil {
			t.Fatal(mode, err)
		}
		want, _ := twoSideOracle(a, b, 4, 4, 3, MergeBalanced, MergeTwoSideOptions{})
		got := make([]int64, len(want))
		s, err := p.Evaluate(got, b, 3, MergeTwoSideOptions{})
		if err != nil || !slices.Equal(got, want) {
			t.Fatal(mode, s, err, got, want)
		}
		if mode == MergeBalanced || mode == MergePrefix {
			q, err := CompileMergeTwoSide(a, 4, 4, mode)
			if err != nil {
				t.Fatal(err)
			}
			fromA, err := q.Evaluate(got, b, 3, MergeTwoSideOptions{})
			if err != nil || fromA != s || !slices.Equal(got, want) {
				t.Fatal(mode, s, fromA, err)
			}
		}
	}
	for i := -1; i < len(a); i++ {
		x := slices.Clone(a)
		if i >= 0 {
			x[i] = 0
		}
		tree, err := CompileMerge(x, 4, 4, MergeOptions{ByRows: i == -1})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tree.TwoSide(); err != ErrShape {
			t.Fatalf("expected import failure at %d, got %v", i, err)
		}
	}
}

func TestMergeTwoSideBudgetAndAlias(t *testing.T) {
	a := []int64{1, 0, 2, 0, -2, 3, 1, 1, 1}
	b := []int64{2, 1, 3, -4, 4, 1, 1, 3, -2}
	expect, _ := twoSideOracle(a, b, 3, 3, 3, MergeBalanced, MergeTwoSideOptions{})
	p, err := CompileMergeTwoSide(a, 3, 3, MergeBalanced)
	if err != nil {
		t.Fatal(err)
	}
	clear(a)
	got := slices.Clone(b)
	s, err := p.Evaluate(got, got, 3, MergeTwoSideOptions{})
	if err != nil || !slices.Equal(got, expect) {
		t.Fatal(s, err, got, expect)
	}
	part := append(slices.Clone(b), 0)
	retry, err := p.Evaluate(part[1:], part[:9], 3, MergeTwoSideOptions{MaxCells: s.Cells})
	if err != nil || retry != s || !slices.Equal(part[1:], expect) {
		t.Fatal(retry, s, err)
	}
	for _, cap := range []int{-1, s.Cells - 1, twoSideLimit + 1} {
		want := ErrShape
		if cap == s.Cells-1 {
			want = ErrMergeLimit
		}
		bad, err := p.Evaluate(got, b, 3, MergeTwoSideOptions{MaxCells: cap})
		if err != want || bad != (MergeTwoSideStats{}) || !slices.Equal(got, expect) {
			t.Fatal(cap, bad, err)
		}
	}
	for _, w := range []int{-1, 0, 2, maxBandInt} {
		if _, err := p.Evaluate(got, b, w, MergeTwoSideOptions{}); err != ErrShape {
			t.Fatal(w, err)
		}
	}
	for _, mode := range []MergeMode{MergeIntervals, MergeWaves, 255} {
		if _, err := CompileMergeTwoSide(a, 3, 3, mode); err != ErrShape {
			t.Fatal(mode, err)
		}
	}
	if _, err := CompileMergeTwoSide(nil, maxBandInt, maxBandInt, MergeBalanced); err != ErrShape {
		t.Fatal(err)
	}
	var nilPlan *MergeTwoSide
	if _, err := nilPlan.Evaluate(nil, nil, 1, MergeTwoSideOptions{}); err != ErrShape {
		t.Fatal(err)
	}
}
