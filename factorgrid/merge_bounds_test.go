package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestMergeGuardAll(t *testing.T) {
	var atFloor, proved, suboptimal int
	// All binary matrices of each shape. Independent split counts
	// and every split tree, without the interval price computation.
	for _, shape := range [][2]int{{3, 4}, {4, 3}} {
		m, n := shape[0], shape[1]
		a := make([]int64, m*n)
		s, _ := newMergeSource(a, m, n, false)
		var optimal func(l, h int) int
		optimal = func(l, h int) int {
			if h <= l+1 {
				return 0
			}
			best := len(a)
			for k := l + 1; k < h; k++ {
				price := slowMergeSplit(s, l, k, h-1)
				best = min(best, optimal(l, k)+optimal(k, h)+price)
			}
			return best
		}
		for mask := 0; mask < 1<<len(a); mask++ {
			for i := range a {
				a[i] = int64(mask >> i & 1)
			}
			p, err := CompileMerge(a, m, n, MergeOptions{Mode: MergeGuarded})
			if err != nil {
				t.Fatal(a, err)
			}
			base, lower, ok := p.GuardBounds()
			want, got := optimal(0, n), p.Stats().Additions
			if !ok || base < 0 || base > lower || lower > want || want > got ||
				(want == base) != (lower == base) || (lower == base && got != base) {
				t.Fatal(m, n, mask, a, ok, base, lower, want, got)
			}
			if base == want {
				atFloor++
			}
			if lower == got {
				proved++
			}
			if want < got {
				suboptimal++
			}
		}
	}
	t.Log("8192 matrices: floor optimal, proved, suboptimal", atFloor, proved, suboptimal)
	if atFloor < 1 || proved <= atFloor || proved == 8192 {
		t.Fatal(atFloor, proved, suboptimal)
	}
}

func TestMergeGuardSparse(t *testing.T) {
	rng := rand.New(rand.NewPCG(73, 562))
	for trial := range 420 {
		m, n := 1+rng.IntN(26), 1+rng.IntN(27)
		var terms []MergeTerm
		a := make([]int64, m*n)
		for i := range a {
			if rng.IntN(9) < trial%10 {
				continue
			}
			v := []int64{1, 1, 1, -5, 2, 1<<63 - 1, -1 << 63}[rng.IntN(7)]
			a[i] = v
			terms = append(terms, MergeTerm{i / n, i % n, v})
		}
		rng.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		for _, tr := range []bool{false, true} {
			opt := MergeOptions{Mode: MergeGuarded, Checks: uint64(m + n + len(terms)), ByRows: tr}
			dense, err := CompileMerge(a, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			q, err := CompileMergeSparse(terms, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			opt.Checks--
			if _, err := CompileMerge(a, m, n, opt); err != ErrMergeLimit {
				t.Fatal("dense checks", err)
			}
			if _, err := CompileMergeSparse(terms, m, n, opt); err != ErrMergeLimit {
				t.Fatal("sparse checks", err)
			}
			exact, err := CompileMerge(a, m, n, MergeOptions{Mode: MergeIntervals, ByRows: tr})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, ok := exact.GuardBounds(); ok {
				t.Fatal("unrequested certificate")
			}
			if _, ok := q.GreedyBound(); ok {
				t.Fatal("wrong certificate")
			}
			if dense.Stats() != q.Stats() || dense.TransposeStats() != q.TransposeStats() {
				t.Fatal(trial, tr)
			}
			b, l, ok := q.GuardBounds()
			b2, l2, ok2 := dense.GuardBounds()
			want, got := exact.Stats(), q.Stats()
			if !ok || !ok2 || b != b2 || l != l2 || b < 0 || b > l || l > want.Additions || want.Additions > got.Additions ||
				got.Multiplies != want.Multiplies || (b == l) != (b == want.Additions) || (b == l && l != got.Additions) {
				t.Fatal(trial, tr, want, got, b, l, b2, l2)
			}
			if len(terms) > 0 {
				checkArithmetic(t, a, m, n, rng, q)
			}
		}
	}
}

func TestMergeGuardCores(t *testing.T) {
	// No contraction by singleton rows is possible. Each disjoint
	// group has R=2 but needs three additions for either internal cut.
	const m = 65535
	var terms []MergeTerm
	a := [9]int64{1, 1, 0, 1, 1, 1, 0, 1, 1}
	for i := 0; i < m; i += 3 {
		for j, x := range a {
			if x != 0 {
				terms = append(terms, MergeTerm{i + j/3, i + j%3, x})
			}
		}
	}
	opt := MergeOptions{Mode: MergeGuarded, Checks: uint64(2*m + len(terms))}
	p, err := CompileMergeSparse(terms, m, m, opt)
	if err != nil {
		t.Fatal(err)
	}
	r, l, ok := p.GuardBounds()
	if !ok || r != 2*(m/3) || l != m || p.Stats().Additions != m {
		t.Fatal(r, l, p.Stats())
	}
	x, y := make([]int64, m), make([]int64, m)
	for i := range x {
		x[i] = int64(i) * -7
	}
	if err := p.Mul(y, x, 1, make([]int64, p.WorkLen())); err != nil {
		t.Fatal(err)
	}
	for i := range m {
		want := x[i/3*3+1]
		if i%3 != 2 {
			want += x[i/3*3]
		}
		if i%3 != 0 {
			want += x[i/3*3+2]
		}
		if y[i] != want {
			t.Fatal(i, y[i], want)
		}
	}
	t.Log("leaves, nonzeros, pair count, lower, result", m, len(terms), r, l, p.Stats())
}
