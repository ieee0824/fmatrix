package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// All prices below use the physical input, including empty leaves and
// singleton rows. No compiler, pair histories or reachability tables.
type tinyExcessOracle struct {
	active, mandatory, adds, reverse, multiplies int
	repeated                                     int
}

type tinyExcessWindows [13][13]int

// Independent of F_b(l). Enumerate every interval and its strongest
// detectable lower bound, keeping disjoint boundary sets.
func (e *tinyExcessWindows) packing(d, k int) int {
	var best [13]int
	for end := 1; end < d; end++ {
		for start := 0; start < end; start++ {
			best[end] = max(best[end], best[start]+min(k, e[start][end+1]))
		}
	}
	return best[d-1]
}

func tinyExcessPrices(a []int64, m, n int, byRows bool) (tinyExcessOracle, tinyExcessWindows) {
	r, d := m, n
	if byRows {
		r, d = n, m
	}
	val := func(i, j int) int64 {
		if byRows {
			return a[j*n+i]
		}
		return a[i*n+j]
	}
	type adjacent struct {
		i, j int
		x, y int64
	}
	type scale struct {
		col int
		v   int64
	}
	pairs := make(map[adjacent]bool)
	prods := make(map[scale]bool)
	used, active := make(map[int]bool), make(map[int]bool)
	nonempty, occurrences := 0, 0
	for i := range r {
		prev := -1
		for j := range d {
			x := val(i, j)
			if x == 0 {
				continue
			}
			used[j] = true
			if x != 1 {
				prods[scale{j, x}] = true
			}
			if prev >= 0 {
				occurrences++
				pairs[adjacent{prev, j, val(i, prev), x}] = true
				active[prev], active[j] = true, true
			}
			prev = j
		}
		if prev >= 0 {
			nonempty++
		}
	}

	// Price a split by equality of the complete restricted vectors.
	const maxTiny = 12
	if d > maxTiny {
		panic("tinyExcessPrices: too many physical leaves")
	}
	var dp tinyExcessWindows
	for w := 2; w <= d; w++ {
		for l := 0; l+w <= d; l++ {
			h := l + w
			dp[l][h] = m * n
			for k := l + 1; k < h; k++ {
				seen := make(map[[maxTiny]int64]bool)
				for i := range r {
					var row [maxTiny]int64
					var left, right bool
					for j := l; j < h; j++ {
						row[j] = val(i, j)
						if row[j] != 0 {
							if j < k {
								left = true
							} else {
								right = true
							}
						}
					}
					if left && right {
						seen[row] = true
					}
				}
				dp[l][h] = min(dp[l][h], dp[l][k]+dp[k][h]+len(seen))
			}
		}
	}
	delta := nonempty - len(used)
	z := tinyExcessOracle{len(active), len(pairs), dp[0][d], dp[0][d] + delta, len(prods), occurrences - len(pairs)}
	if byRows {
		z.adds, z.reverse = z.reverse, z.adds
		z.mandatory += delta
	}
	for l := range d {
		for h := l + 2; h <= d; h++ {
			for pair := range pairs {
				if l <= pair.i && pair.j < h {
					dp[l][h]--
				}
			}
		}
	}
	return z, dp
}

// All unit vectors at once catch a wrong witness even if a scalar probe
// happens to agree. The final lane also exercises int64 wraparound.
func checkExcessMatrix(t *testing.T, p *MergeTree, a []int64, m, n int) {
	t.Helper()
	if p.Rows() != m || p.Cols() != n {
		t.Fatal("shape", m, n, p.Rows(), p.Cols())
	}
	work := make([]int64, p.WorkLen())
	for _, tr := range []bool{false, true} {
		r, d, apply := m, n, p.Mul
		if tr {
			r, d, apply = n, m, p.MulTranspose
		}
		w := d + 1
		x, y := make([]int64, d*w), make([]int64, r*w)
		for j := range d {
			x[j*w+j] = 1
			x[j*w+d] = int64(1<<63-1) - int64(j)*17
		}
		for i := range y {
			y[i] = -7
		}
		want := reference(a, x, m, n, w, tr)
		if err := apply(y, x, w, work); err != nil || !slices.Equal(y, want) {
			t.Fatal("matrix", m, n, tr, err, a, y, want)
		}
	}
}

func exerciseTinyExcess(t *testing.T, a []int64, m, n int, byRows bool, rng *rand.Rand, all bool) int {
	t.Helper()
	want, windows := tinyExcessPrices(a, m, n, byRows)
	e := want.adds - want.mandatory
	d := n
	if byRows {
		d = m
	}
	var terms []MergeTerm
	for i, v := range a {
		if v != 0 {
			terms = append(terms, MergeTerm{i / n, i % n, v})
		}
	}
	stop := e
	if all {
		stop++
	}
	for b := 0; b <= stop; b++ {
		rng.Shuffle(len(terms), func(i, j int) { terms[i], terms[j] = terms[j], terms[i] })
		p, s, err := CompileMergeExcess(terms, m, n, b, MergeSearchOptions{ByRows: byRows})
		k := 1 + min(b, want.repeated)
		if s.Active != want.active || s.Mandatory != want.mandatory ||
			s.Lower != want.mandatory+windows.packing(d, k) || s.Lower > want.adds ||
			s.Budget != k-1 || s.Paid < 0 || s.Paid > e || s.Updates < 0 {
			t.Fatal("stats", m, n, byRows, b, a, want, s, err)
		}
		if b < e {
			// This lower bound is for Mul, including on a failed ByRows run.
			if p != nil || err != ErrMergeExcess || s.Lower <= want.mandatory+b || s.Paid != 0 {
				t.Fatal("miss", m, n, byRows, b, a, want, s, err)
			}
			continue
		}
		if p == nil || err != nil || s.Lower != want.adds || (e > 0) != (s.Paid > 0) {
			t.Fatal("hit", m, n, byRows, b, a, want, s, err)
		}
		f, rev := p.Stats(), p.TransposeStats()
		if f.Additions != want.adds || rev.Additions != want.reverse ||
			f.Multiplies != want.multiplies || rev.Multiplies != want.multiplies {
			t.Fatal("wrong prices", m, n, byRows, b, a, want, s, f, rev)
		}
		if all || e != 0 {
			checkExcessMatrix(t, p, a, m, n)
		}
	}
	return e
}

func TestMergeExcessBinarySmall(t *testing.T) {
	rng := rand.New(rand.NewPCG(319532, 70137))
	var missed [2]int
	for mask := range 1 << 12 {
		a := make([]int64, 12)
		for j := range a {
			a[j] = int64(mask >> j & 1)
		}
		for i, tr := range []bool{false, true} {
			e := exerciseTinyExcess(t, a, 3, 4, tr, rng, false)
			if e < 0 || e > 1 {
				t.Fatal(mask, tr, e)
			}
			missed[i] += e
		}
	}
	if missed != [2]int{138, 156} {
		t.Fatal("zero-budget misses", missed)
	}
}

func TestMergeExcessTinySigned(t *testing.T) {
	rng := rand.New(rand.NewPCG(972081, 370))
	values := []int64{0, 0, 0, 1, 1, 1, 1, -1, -1 << 63, 1<<63 - 1}
	for z := range 240 {
		m, n := 1+rng.IntN(8), 1+rng.IntN(8)
		a := make([]int64, m*n)
		for j := range a {
			switch z % 6 {
			case 0:
				a[j] = int64(rng.IntN(2))
			case 1:
				a[j] = int64(1 + rng.IntN(2))
			case 2:
				if rng.IntN(5) == 0 {
					a[j] = int64(rng.Uint64())
				}
			default:
				a[j] = values[rng.IntN(len(values))]
			}
		}
		if z%4 == 3 && m >= 2 {
			copy(a[(m-1)*n:], a[:n])
		}
		for _, tr := range []bool{false, true} {
			exerciseTinyExcess(t, a, m, n, tr, rng, true)
		}
	}
}

func TestMergeExcessUnions(t *testing.T) {
	rng := rand.New(rand.NewPCG(25911, 3749))
	// These obstructions share a leaf but no boundary. In the transpose
	// their union also requires a negative correction on every failure.
	for k := 1; k <= 4; k++ {
		m, n := 3*k, 2*k+1
		a := make([]int64, m*n)
		for i := range k {
			for j, row := range [3][3]int64{{1, 1, 0}, {1, 1, 1}, {0, 1, 1}} {
				copy(a[(3*i+j)*n+2*i:], row[:])
			}
		}
		for _, tr := range []bool{false, true} {
			if e := exerciseTinyExcess(t, a, m, n, tr, rng, true); e != k {
				t.Fatal("endpoint union", k, tr, e)
			}
		}
	}
	// Multiple equal thresholds at a single split. A one-bit
	// "this pair disagrees" flag would charge one instead of k-1.
	for k := 2; k <= 6; k++ {
		a := []int64{1, 1, 1}
		for v := int64(2); v <= int64(k); v++ {
			a = append(a, 1, 1, v, v, 1, 1)
		}
		if e := exerciseTinyExcess(t, a, 2*k-1, 3, false, rng, true); e != k-1 {
			t.Fatal("tied thresholds", k, e)
		}
	}
	// Missing combinations, a duplicate, internal holes, a singleton
	// outside the active projection and an entirely empty final row.
	a := make([]int64, 9*7)
	for i, uv := range [][2]int64{{0, 0}, {1, 0}, {1, 1}, {2, 1}, {0, 2}, {2, 0}, {2, 0}} {
		copy(a[i*7:], []int64{uv[0], 0, 1, 0, 1, 0, uv[1]})
	}
	a[7*7+1] = 1
	for _, tr := range []bool{false, true} {
		if e := exerciseTinyExcess(t, a, 9, 7, tr, rng, true); e != 1 {
			t.Fatal("partial Cartesian product", tr, e)
		}
	}
}

func TestMergeExcessBadInput(t *testing.T) {
	terms := []MergeTerm{{0, 2, 1}, {1, 2, -2}, {0, 0, 4}, {2, 0, 7}}
	for _, tr := range []bool{false, true} {
		for _, bad := range [][]MergeTerm{
			{{0, 0, 0}}, {{-1, 0, 1}}, {{3, 0, 1}}, {{0, -1, 1}}, {{0, 3, 1}},
			append(slices.Clone(terms), MergeTerm{0, 2, -1}),
			append(slices.Clone(terms), terms[0]),
		} {
			p, _, err := CompileMergeExcess(bad, 3, 3, 0, MergeSearchOptions{ByRows: tr})
			if p != nil || err != ErrShape {
				t.Fatal("entry", bad, tr, err)
			}
		}
		for _, shape := range [][3]int{{0, 3, 0}, {3, 0, 0}, {3, 3, -1}, {linearMax + 1, 3, 0}} {
			p, _, err := CompileMergeExcess(nil, shape[0], shape[1], shape[2], MergeSearchOptions{ByRows: tr})
			if p != nil || err != ErrShape {
				t.Fatal("shape or budget", shape, tr, err)
			}
		}
		for _, opt := range []MergeSearchOptions{
			{ByRows: tr, Gates: -1}, {ByRows: tr, Gates: linearMax + 1},
			{ByRows: tr, Checks: 9}, {ByRows: tr, Gates: 1},
		} {
			want := ErrMergeLimit
			if opt.Gates < 0 || opt.Gates > linearMax {
				want = ErrShape
			}
			if p, _, err := CompileMergeExcess(terms, 3, 3, 0, opt); p != nil || err != want {
				t.Fatal("resource or shape", opt, want, err)
			}
		}
	}
}

// A public hit can hide incorrect thresholds on subwindows. Test the
// entire frontier with physical holes left in place and K deliberately
// larger than necessary for some histories.
func TestMergeExcessAllWindows(t *testing.T) {
	rng := rand.New(rand.NewPCG(83128, 53074))
	for z := range 144 {
		m, n := 3+rng.IntN(8), 3+rng.IntN(8)
		a := make([]int64, m*n)
		var entries []mergeEntry
		for j := range a {
			v := int64(rng.IntN(2))
			if z%2 != 0 {
				v = []int64{0, 0, 1, 1, 1, -1 << 63, -1}[rng.IntN(7)]
			}
			a[j] = v
			if v != 0 {
				entries = append(entries, mergeEntry{leaf: j % n, out: j / n, value: v})
			}
		}
		rng.Shuffle(len(entries), func(i, j int) { entries[i], entries[j] = entries[j], entries[i] })
		_, e := tinyExcessPrices(a, m, n, false)
		pairs := scanExcessPairs(n, m, entries)
		for k := 1; k <= 4; k++ {
			f := excessFrontiers(pairs, k)
			if f.packed() != e.packing(n, k) {
				t.Fatal("packing", z, k, a, f.packed(), e.packing(n, k))
			}
			for l := range n {
				for h := l + 1; h <= n; h++ {
					if got := f.budget(l, h); got != min(k, e[l][h]) {
						t.Fatal("window", z, m, n, k, l, h, a, got, e[l][h])
					}
				}
				for b, got := range f.row(l) {
					want := l + 1
					for h := l + 2; h <= n; h++ {
						if e[l][h] <= b {
							want = h
						}
					}
					if got != want {
						t.Fatal("front", z, m, n, k, l, b, a, got, want)
					}
				}
			}
		}
	}
}

func TestMergeExcessSaturation(t *testing.T) {
	// One common pair with K distinct left breaks. Its all-immediate
	// state is the (K+1)-st update, counting initialization.
	for k := 1; k <= 8; k++ {
		var entries []mergeEntry
		for i := 0; i <= k; i++ {
			if i < k {
				entries = append(entries, mergeEntry{leaf: i, out: i, value: 1})
			}
			for j := k; j <= k+1; j++ {
				entries = append(entries, mergeEntry{leaf: j, out: i, value: 1})
			}
		}
		p := scanExcessPairs(k+2, k+1, entries)
		f := excessFrontiers(p, k)
		if f.updates != k+1 {
			t.Fatal("saturation", k, f.updates)
		}
	}
}

func TestMergeExcessResourceBoundary(t *testing.T) {
	terms := []MergeTerm{
		{0, 0, 1}, {0, 1, 1}, {1, 0, 1}, {1, 1, 1}, {1, 2, 1}, {2, 1, 1}, {2, 2, 1},
	}
	for _, tr := range []bool{false, true} {
		for _, b := range []int{0, 1, 2, int(^uint(0) >> 1)} {
			k := 1 + min(b, 2)
			opt := MergeSearchOptions{ByRows: tr, Checks: uint64(13 + k*(7+3*k))}
			p, s, err := CompileMergeExcess(terms, 3, 3, b, opt)
			if s.Mandatory != 2 || s.Lower != 3 || s.Budget != k-1 {
				t.Fatal("checked boundary", b, tr, s, err)
			}
			if b == 0 {
				if p != nil || err != ErrMergeExcess {
					t.Fatal("allowance", tr, err)
				}
			} else if err != nil || p == nil || s.Paid != 1 {
				t.Fatal("clipped allowance", b, tr, s, err)
			}
			opt.Checks--
			if p, _, err := CompileMergeExcess(terms, 3, 3, b, opt); p != nil || err != ErrMergeLimit {
				t.Fatal("resource", b, tr, err)
			}
		}
	}
}
