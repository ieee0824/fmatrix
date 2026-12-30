package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Price every cut by its full dense restrictions, including outputs
// that never cross the original parent. No sparse labels are reused.
type rotOracle struct {
	cost, guard           [10][10][10]int
	active, entries, gaps int
}

func newRotOracle(a []int64, m, n int, tr bool) *rotOracle {
	o := new(rotOracle)
	d, r := n, m
	if tr {
		d, r = m, n
	}
	at := func(i, j int) int64 {
		if tr {
			return a[j*n+i]
		}
		return a[i*n+j]
	}
	use := make([]bool, d)
	for i := range r {
		nz := 0
		for j := range d {
			if at(i, j) != 0 {
				nz++
			}
		}
		if nz >= 2 {
			o.entries += nz
			o.gaps += nz - 1
			for j := range d {
				use[j] = use[j] || at(i, j) != 0
			}
		}
	}
	var dense []int64
	for i := range r {
		for j, active := range use {
			if active {
				dense = append(dense, at(i, j))
			}
		}
	}
	o.active = len(dense) / r
	if o.active > 9 {
		panic("test oracle has at most nine active leaves")
	}
	for l := 0; l < o.active; l++ {
		for k := l + 1; k < o.active; k++ {
			for h := k + 1; h <= o.active; h++ {
				base, left, right, excess := directGuards(dense, o.active, l, k, h)
				o.cost[l][k][h] = base + excess
				o.guard[l][k][h] = left + right
			}
		}
	}
	return o
}

type rotCandidate struct {
	lo, hi, cost int
	x, y         *rotCandidate
}

func (o *rotOracle) join(x, y *rotCandidate) *rotCandidate {
	return &rotCandidate{x.lo, y.hi, x.cost + y.cost + o.cost[x.lo][x.hi][y.hi], x, y}
}

func (o *rotOracle) seed(l, h int, mode MergeMode) *rotCandidate {
	if h-l <= 1 {
		return &rotCandidate{lo: l, hi: h}
	}
	k := (l + h) / 2
	switch mode {
	case MergePrefix:
		k = h - 1
	case MergeGuarded:
		k = l + 1
		for j := k + 1; j < h; j++ {
			if o.guard[l][j][h] < o.guard[l][k][h] {
				k = j
			}
		}
	}
	return o.join(o.seed(l, k, mode), o.seed(k, h, mode))
}

// Enumerate complete trees in tie-breaking order. The same suffix
// reached by two paths is intentionally enumerated twice.
func (o *rotOracle) reconnect(x, y *rotCandidate, left, right int, visit func(*rotCandidate)) {
	visit(o.join(x, y))
	if left > 0 && x.x != nil {
		o.reconnect(x.y, y, left-1, right, func(t *rotCandidate) {
			visit(o.join(x.x, t))
		})
	}
	if right > 0 && y.x != nil {
		o.reconnect(x, y.x, left, right-1, func(t *rotCandidate) {
			visit(o.join(t, y.y))
		})
	}
}

func (o *rotOracle) pass(p *rotCandidate, stats *MergeRotationStats) *rotCandidate {
	if p.x == nil {
		return p
	}
	x, y := o.pass(p.x, stats), o.pass(p.y, stats)
	if o.cost[x.lo][x.hi][y.hi] == 0 {
		return o.join(x, y)
	}
	left, right := 1, 1
	for t := x; t.x != nil && left <= stats.Reach; t = t.y {
		left++
	}
	for t := y; t.x != nil && right <= stats.Reach; t = t.x {
		right++
	}
	stats.States += uint64(left * right)
	var best *rotCandidate
	o.reconnect(x, y, stats.Reach, stats.Reach, func(t *rotCandidate) {
		if best == nil || t.cost < best.cost {
			best = t
		}
	})
	// Each opening increases the original cut's depth by one.
	for t := best; t.x.hi != x.hi; {
		stats.Moves++
		if t.x.hi < x.hi {
			t = t.y
		} else {
			t = t.x
		}
	}
	return best
}

func (o *rotOracle) search(opt MergeRotationOptions) MergeRotationStats {
	var z MergeRotationStats
	if o.active == 0 {
		return z
	}
	z.Active = o.active
	z.Reach = min(o.active-2, max(1, opt.Reach))
	p := o.seed(0, o.active, opt.Seed)
	z.Initial = p.cost
	for range max(1, opt.Passes) {
		before := p.cost
		p = o.pass(p, &z)
		z.Gaps += uint64(o.gaps)
		z.Passes++
		if p.cost == before {
			break
		}
	}
	z.Final = p.cost
	return z
}

// Independent of the seed and of reach. Used to distinguish exact
// solutions from local minima on the small regression examples.
func (o *rotOracle) minimum(l, h int) int {
	if h-l < 2 {
		return 0
	}
	best := o.entries
	for k := l + 1; k < h; k++ {
		best = min(best, o.minimum(l, k)+o.minimum(k, h)+o.cost[l][k][h])
	}
	return best
}

func checkRotOracle(t *testing.T, a []int64, m, n int, opt MergeRotationOptions) MergeRotationStats {
	t.Helper()
	o := newRotOracle(a, m, n, opt.ByRows)
	want := o.search(opt)
	row, col := make([]bool, m), make([]bool, n)
	var terms []MergeTerm
	delta := 0
	// Reverse input order to exercise the sparse ordering step.
	for i := len(a) - 1; i >= 0; i-- {
		if a[i] == 0 {
			continue
		}
		r, c := i/n, i%n
		terms = append(terms, MergeTerm{r, c, a[i]})
		if !row[r] {
			row[r] = true
			delta--
		}
		if !col[c] {
			col[c] = true
			delta++
		}
	}
	// An adjoint adds one accumulation per extra nonempty output,
	// and saves one per extra used input. Include singleton terms.
	if opt.ByRows {
		want.Initial += delta
		want.Final += delta
	}
	opt.Checks = uint64(m + n + len(terms))
	if o.active != 0 {
		opt.Checks += uint64(max(1, opt.Passes)) * uint64(o.entries+o.active) * uint64(1+want.Reach)
	}
	original := slices.Clone(terms)
	p, got, err := CompileMergeRotations(terms, m, n, opt)
	if err != nil || !slices.Equal(terms, original) || p == nil || p.Rows() != m || p.Cols() != n ||
		got != want || p.Stats().Additions != want.Final || p.TransposeStats().Additions != want.Final-delta {
		t.Fatalf("matrix %dx%d %v opts=%+v got=%+v want=%+v err=%v", m, n, a, opt, got, want, err)
	}
	// Price the requested pass count, including rounds skipped on
	// convergence. Subtracting a single check must fail.
	opt.Checks--
	if _, _, e := CompileMergeRotations(terms, m, n, opt); e != ErrMergeLimit {
		t.Fatalf("checks %dx%d %v opts=%+v err=%v", m, n, a, opt, e)
	}
	work := make([]int64, p.WorkLen())
	for i := range work {
		work[i] = -1234567
	}
	for _, tr := range []bool{false, true} {
		apply, d := p.Mul, n
		if tr {
			apply, d = p.MulTranspose, m
		}
		for _, width := range []int{1, 3} {
			x := make([]int64, width*d)
			for i := range x {
				x[i] = int64(i+1) * 6364136223846793005
			}
			ref := reference(a, x, m, n, width, tr)
			y := make([]int64, len(ref))
			for i := range y {
				y[i] = 777
			}
			if e := apply(y, x, width, work); e != nil || !slices.Equal(y, ref) {
				t.Fatalf("product %dx%d %v opts=%+v transpose=%v width=%d got=%v want=%v err=%v", m, n, a, opt, tr, width, y, ref, e)
			}
		}
	}
	return got
}

func TestMergeRotationsExamples(t *testing.T) {
	for _, tc := range []struct {
		rows                 []string
		first, optimum       int
		reach1, reach2, full []int
	}{
		// The same three outputs cross the outer cut. An extra
		// noncrossing user of the left sum prevents its elimination.
		{[]string{"111", "111", "011"}, 3, 2, []int{2, 2}, []int{2, 2}, []int{2, 2}},
		{[]string{"111", "111", "011", "110"}, 3, 3, []int{3}, []int{3}, []int{3}},
		// Even unrestricted reach can stop above the interval optimum.
		{[]string{"00011", "00101", "11101"}, 5, 4, []int{5}, []int{5}, []int{5}},
		{[]string{"00011", "00111", "11111"}, 7, 4, []int{5, 4, 4}, []int{4, 4}, []int{4, 4}},
		// A wider search can commit to a worse child. At convergence,
		// reach two pays nine additions, while reach one pays eight.
		{[]string{"000011", "000110", "111100", "011100", "010111", "001111"}, 13, 8,
			[]int{9, 8, 8}, []int{9, 9}, []int{8, 8}},
	} {
		m, n := len(tc.rows), len(tc.rows[0])
		var a []int64
		for _, row := range tc.rows {
			for _, v := range row {
				a = append(a, int64(v-'0'))
			}
		}
		if got := newRotOracle(a, m, n, false).minimum(0, n); got != tc.optimum {
			t.Fatal(tc.rows, "optimum", got, tc.optimum)
		}
		for j, path := range [][]int{tc.reach1, tc.reach2, tc.full} {
			reach := []int{1, 2, int(^uint(0) >> 1)}[j]
			for passes := 1; passes <= len(path)+1; passes++ {
				opt := MergeRotationOptions{Seed: MergePrefix, Reach: reach, Passes: passes}
				stats := checkRotOracle(t, a, m, n, opt)
				round := min(passes, len(path))
				if stats.Initial != tc.first || stats.Final != path[round-1] || stats.Passes != round {
					t.Fatal(tc.rows, reach, passes, stats, path)
				}
			}
		}
	}
}

func TestMergeRotationsTie(t *testing.T) {
	// With the balanced seed and default reach, preferring right over
	// left on an improving tie costs seven instead of six at the root.
	a := []int64{
		0, 0, 1, 1, 0, 0, 0,
		0, 1, 0, 0, 1, 1, 1,
		1, 0, 1, 1, 1, 1, 0,
	}
	got := checkRotOracle(t, a, 3, 7, MergeRotationOptions{})
	if got.Initial != 8 || got.Final != 6 || got.Passes != 1 {
		t.Fatal(got)
	}
}

func TestMergeRotationsBinary(t *testing.T) {
	// All 2^11 families of four-bit rows containing at least two ones.
	// Omitting rows exercises inactive coordinates and unused cuts.
	rows := []int{3, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15}
	for mask := 0; mask < 1<<len(rows); mask++ {
		a := make([]int64, 4*len(rows))
		for i, row := range rows {
			if mask>>i&1 != 0 {
				for j := range 4 {
					a[4*i+j] = int64(row >> j & 1)
				}
			}
		}
		opt := MergeRotationOptions{Passes: 3, Reach: 1 + mask%2, Seed: []MergeMode{MergeBalanced, MergePrefix, MergeGuarded}[mask%3]}
		got := checkRotOracle(t, a, len(rows), 4, opt)
		if opt.Seed == MergeBalanced {
			// In a 2+2 split all five four-leaf trees are legal.
			o := newRotOracle(a, len(rows), 4, false)
			if got.Final != o.minimum(0, o.active) {
				t.Fatal(mask, got)
			}
		}
	}
}

func TestMergeRotationsSigned(t *testing.T) {
	rng := rand.New(rand.NewPCG(347196, 64009))
	modes := []MergeMode{MergeBalanced, MergePrefix, MergeGuarded}
	values := []int64{1, 1, 1, 2, -1, -5, 1<<63 - 1, -1 << 63}
	for trial := range 140 {
		m, n := 1+rng.IntN(9), 1+rng.IntN(9)
		a := make([]int64, m*n)
		for i := range a {
			if i >= n && i/n%4 == 3 {
				a[i] = a[i-n]
			} else if rng.IntN(9) >= trial%10 {
				a[i] = values[rng.IntN(len(values))]
			}
		}
		for _, tr := range []bool{false, true} {
			for _, mode := range modes {
				opt := MergeRotationOptions{Seed: mode, Reach: trial % 7, Passes: trial % 5}
				opt.ByRows = tr
				checkRotOracle(t, a, m, n, opt)
			}
		}
	}
}

func TestMergeRotationsLimits(t *testing.T) {
	terms := []MergeTerm{{0, 0, 1}, {0, 1, 1}, {0, 2, 1}, {0, 3, 1}, {1, 1, 2}}
	for _, bad := range [][]MergeTerm{append(terms, terms[0]), {{-1, 1, 1}}, {{1, 4, 2}}, {{0, 0, 0}}} {
		if _, _, e := CompileMergeRotations(bad, 2, 4, MergeRotationOptions{}); e != ErrShape {
			t.Fatal(bad, e)
		}
	}
	for _, bad := range []MergeRotationOptions{
		{Seed: MergeIntervals}, {Seed: MergeGreedy}, {Seed: MergeCores}, {Seed: MergeWaves}, {Seed: 255},
		{Reach: -1}, {Passes: -1}, {MergeSearchOptions: MergeSearchOptions{Gates: -1}},
	} {
		if _, _, e := CompileMergeRotations(terms, 2, 4, bad); e != ErrShape {
			t.Fatal(bad, e)
		}
	}
	for _, limited := range []MergeRotationOptions{
		{MergeSearchOptions: MergeSearchOptions{Gates: 1}},
		{MergeSearchOptions: MergeSearchOptions{Checks: 10}},
		{Passes: int(^uint(0) >> 1), Reach: 4},
	} {
		if _, _, e := CompileMergeRotations(terms, 2, 4, limited); e != ErrMergeLimit {
			t.Fatal(limited, e)
		}
	}
	// No shared support in the construction direction. Even a huge
	// pass limit is free. The adjoint must still add the two copies.
	opt := MergeRotationOptions{Seed: MergeGuarded, Passes: int(^uint(0) >> 1)}
	opt.ByRows = true
	got := checkRotOracle(t, []int64{1, 2, 0, 0, 0, 0}, 2, 3, opt)
	if got.Active != 0 || got.Final != 1 || got.Passes != 0 {
		t.Fatal(got)
	}
}
