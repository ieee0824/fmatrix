package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate actual arities, including all choices discarded by the
// planner. Count remaining binary references and row operands directly.
func byteRunOracle(c []int, gates, products int) (short []int, wide int) {
	full := 0
	for _, r := range c {
		full += max(0, r-1)
	}
	short = make([]int, full+1)
	wide = 1 << 30
	for i := range short {
		short[i] = wide
	}
	var visit func(int, int, int, int, int)
	visit = func(i, last, runs, left, out int) {
		if i == len(c) {
			refs := 2*left + out
			fixed := 8 * (products + runs + (products+refs+63)/64)
			wide = min(wide, fixed+4*refs)
			loss := left - (gates - full)
			short[loss] = min(short[loss], fixed+2*refs)
			return
		}
		lo := 1
		if c[i] == 0 {
			lo = 0
		}
		for k := lo; k <= max(1, c[i]); k++ {
			next := runs
			if k != last {
				next++
			}
			visit(i+1, k, next, left-max(0, k-1), out+k)
		}
	}
	visit(0, -1, 0, gates, 0)
	for i := 1; i < len(short); i++ {
		short[i] = min(short[i], short[i-1])
	}
	return
}

func checkByteRunPrices(t *testing.T, c []int, products, extra int) {
	t.Helper()
	gates := extra
	for _, r := range c {
		gates += max(0, r-1)
	}
	short, wide := byteRunOracle(c, gates, products)
	for b := -1; b < len(short); b++ {
		m := newByteRunModel(c, 65535-products-extra-b, products, gates)
		want := wide
		if b >= 0 {
			want = min(want, short[b])
		}
		x, lower, dual := m.choose()
		left, refs, prev, runs := gates, 0, -1, 0
		for i, d := range x {
			k := c[i] - int(d)
			if c[i] == 0 {
				k = int(d)
			}
			if k < 0 || k > max(1, c[i]) || k == 0 && c[i] != 0 {
				t.Fatal("arity", c, x)
			}
			if prev != k {
				runs++
			}
			prev = k
			left -= max(0, k-1)
			refs += k
		}
		w := 2
		if 1+65535-products-extra-b+products+left > 65536 {
			w = 4
		}
		refs += 2 * left
		got := w*refs + 8*(products+runs+(products+refs+63)/64)
		if lower > want || got < want || got-lower > 20 || lower%2 != 0 ||
			(!dual || b < 0 || b == len(short)-1) && lower != got {
			t.Fatal("certificate", c, products, extra, b, got, want, lower, dual, x)
		}
	}
}

func TestMergeByteRunPrices(t *testing.T) {
	// Include zero rows, all budgets and different bitmap phases.
	for n, cases := 1, 5; n <= 4; n, cases = n+1, cases*5 {
		c := make([]int, n)
		for sample := range cases {
			z := sample
			for i := range c {
				c[i], z = z%5, z/5
			}
			for _, products := range []int{0, 57, 63} {
				checkByteRunPrices(t, c, products, sample%4)
			}
		}
	}
	for products := range 64 {
		checkByteRunPrices(t, []int{2, 4, 3, 2, 1}, products, products%3)
	}
	for _, c := range [][]int{{17, 12, 1}, {1, 16, 0, 9}, {0, 13, 3, 11}, {2, 1, 4, 1}} {
		checkByteRunPrices(t, c, 37, 3)
	}
}

func TestMergeByteRunCheckpoints(t *testing.T) {
	// Keep all isolated empty rows in one run. Skipping one would
	// incur two headers while saving one reference and at most one mark word.
	for _, n := range []int{63, 64, 65, 128, 129, 2048} {
		c := make([]int, 2*n+1)
		for i := 0; i < len(c); i += 2 {
			c[i] = 1
		}
		for _, inputs := range []int{1, 65536} {
			b := newByteRunModel(c, inputs, 0, 0)
			path, lower, dual := b.choose()
			v := b.measure(path)
			w := 2
			if inputs == 65536 {
				w = 4
			}
			want := w*len(c) + 8*(1+(len(c)+63)/64)
			if v.runs != 1 || v.rolled != n || lower != want || dual {
				t.Fatal(n, inputs, v, lower, want)
			}
		}
	}
}

func TestMergeByteRunRounding(t *testing.T) {
	// A second header pays for itself by dropping three references
	// and an entire word of reverse marks.
	a := make([]int64, 67)
	for i := range 64 {
		a[i] = 1
	}
	p, err := CompileMerge(a, len(a), 1, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	plain, _, err := p.RunTape(0, 4)
	if err != nil || plain.Stats().IndexBytes != 158 {
		t.Fatal(err, plain)
	}
	q, z, err := p.ByteRunTape(0)
	if err != nil || z.IndexBytes != 152 || !z.Exact() || z.Runs != 2 || z.Skipped != 3 {
		t.Fatal(err, z)
	}
	k := make([]int, len(a))
	if err := q.RunArities(k); err != nil {
		t.Fatal(err)
	}
	for i, v := range a {
		if k[i] != int(v) {
			t.Fatal("trace", i, k[i])
		}
	}
	checkTapePanel(t, a, len(a), 1, q, rand.New(rand.NewPCG(956, 73)))
}

func TestMergeByteRunCrossing(t *testing.T) {
	for _, tc := range []struct {
		c                   []int
		inputs, bits, bytes int
		scaled, dual        bool
	}{
		{[]int{1, 2}, 65535, 16, 30, false, false},
		{[]int{1, 2}, 65534, 16, 38, true, false},
		// A short optimum within its zero budget can lose to a wide tape.
		{[]int{0, 2, 1}, 65535, 32, 36, false, false},
		// No scalar resource price alone supports the winning choice.
		{[]int{2, 0, 2}, 65534, 16, 36, false, true},
		{[]int{2, 1, 4, 1}, 65532, 16, 46, false, true},
	} {
		var terms []MergeTerm
		for i, c := range tc.c {
			for range c {
				terms = append(terms, MergeTerm{Row: i, Col: len(terms), Value: 1})
			}
		}
		if tc.scaled {
			terms[0].Value = -7
		}
		p, err := CompileMergeSparse(terms, len(tc.c), tc.inputs, MergeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		q, s, err := p.ByteRunTape(0)
		if err != nil || s.IndexBits != tc.bits || s.IndexBytes != tc.bytes || s.Dual != tc.dual ||
			s.LowerBound > tc.bytes || s.IndexBytes != q.Stats().IndexBytes || s.IndexBytes-s.LowerBound > 20 {
			t.Fatal("width", tc, s, err)
		}
		x, y, w := make([]int64, tc.inputs), make([]int64, len(tc.c)), make([]int64, q.WorkLen())
		want := make([]int64, len(y))
		for _, e := range terms {
			x[e.Col] = int64(e.Col + 1)
			want[e.Row] += x[e.Col] * e.Value
		}
		if q.Mul(y, x, 1, w) != nil || !slices.Equal(y, want) {
			t.Fatal("wide product", tc, y, want)
		}
		if q.MulTranspose(x, y, 1, w) != nil {
			t.Fatal("transpose", tc)
		}
		for _, e := range terms {
			if x[e.Col] != want[e.Row]*e.Value {
				t.Fatal("wide transpose", tc, e)
			}
		}
	}
}

func TestMergeByteRunProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(947, 12))
	for trial := range 42 {
		m, n := 1+rng.IntN(16), 1+rng.IntN(19)
		if trial%4 == 0 {
			m = n
		}
		a := make([]int64, m*n)
		for i := range a {
			if trial%7 != 0 && i/n%5 != 1 {
				a[i] = int64(rng.IntN(5) - 2)
				if trial%4 == 3 {
					a[i] = int64(rng.Uint64())
				}
			}
		}
		for _, tr := range []bool{false, true} {
			p, err := CompileMerge(a, m, n, MergeOptions{Mode: MergeMode(trial % 5), ByRows: tr})
			if err != nil {
				t.Fatal(err)
			}
			for _, limit := range []int{0, 1, 2, 4} {
				q, z, err := p.ByteRunTape(limit)
				if err != nil || !z.Exact() || z.IndexBits != 16 || z.IndexBytes != q.Stats().IndexBytes ||
					z.References != q.Layout().References || z.Runs != q.Layout().Runs ||
					p.Stats().Additions != q.Stats().Additions || p.TransposeStats().Additions != q.TransposeStats().Additions ||
					p.Stats().Multiplies != q.Stats().Multiplies {
					t.Fatal(err, z)
				}
				k := make([]int, len(p.program.out))
				if q.RunArities(k) != nil || q.RunArities(k[1:]) != ErrShape {
					t.Fatal("arity length")
				}
				runs, expanded, skipped, widest := 0, 0, 0, 0
				for i, v := range k {
					if i == 0 || k[i-1] != v {
						runs++
					}
					expanded += max(0, v-1)
					widest = max(widest, v)
					if v == 0 {
						skipped++
					}
				}
				if z.Runs != runs || z.Expanded != expanded || z.Skipped != skipped ||
					z.Widest != widest || limit > 0 && widest > limit {
					t.Fatal("trace", z, k)
				}
				checkArithmetic(t, a, m, n, rng, q)
				checkTapePanel(t, a, m, n, q, rng)
			}
		}
	}
}

func TestMergeByteRunLimits(t *testing.T) {
	var p *MergeTree
	if _, _, err := p.ByteRunTape(0); err != ErrShape {
		t.Fatal("nil tree")
	}
	if _, _, err := new(MergeTree).ByteRunTape(0); err != ErrShape {
		t.Fatal("empty tree")
	}
	p, err := CompileMerge([]int64{1}, 1, 1, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.ByteRunTape(-1); err != ErrShape {
		t.Fatal("negative limit")
	}
	q, err := p.Tape(MergeBinaryTape)
	if err != nil || q.RunArities(make([]int, 1)) != ErrShape || (*MergeTape)(nil).RunArities(nil) != ErrShape {
		t.Fatal("not a run tape", err)
	}
}
