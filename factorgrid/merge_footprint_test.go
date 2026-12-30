package factorgrid

import (
	"math/rand/v2"
	"testing"
)

// Enumerate actual row lengths, including all discarded choices.
// Charge the remaining binary references and work slots directly.
func footprintOracle(c []int, inputs, products, gates, lanes int) uint64 {
	best := ^uint64(0)
	var visit func(int, int, int, int, int)
	visit = func(i, prev, left, rows, runs int) {
		if i == len(c) {
			slots := 1 + inputs + products + left
			w := 2
			if slots > 65536 {
				w = 4
			}
			refs := 2*left + rows
			index := w*refs + 8*(products+runs+(products+refs+63)/64)
			best = min(best, uint64(index)+8*uint64(lanes)*uint64(slots))
			return
		}
		lo := 1
		if c[i] == 0 {
			lo = 0
		}
		for k := lo; k <= max(1, c[i]); k++ {
			j := runs
			if k != prev {
				j++
			}
			visit(i+1, k, left-max(0, k-1), rows+k, j)
		}
	}
	visit(0, -1, gates, 0, 0)
	return best
}

func checkFootprintPrices(t *testing.T, c []int, products, extra int) {
	t.Helper()
	gates := extra
	for _, r := range c {
		gates += max(0, r-1)
	}
	for b := -1; b <= gates-extra; b++ {
		n := 65535 - products - extra - b
		m := newByteRunModel(c, n, products, gates)
		for _, lanes := range []int{1, 2, 4, 9} {
			path, _, optimum := m.footprint(lanes)
			v := m.measure(path)
			w := m.width(v)
			slots := 1 + n + products + gates - m.expand + v.loss
			got := uint64(m.bytes(v, w)) + 8*uint64(slots)*uint64(lanes)
			want := footprintOracle(c, n, products, gates, lanes)
			if got != want || optimum+8*uint64(lanes*(slots-v.loss)) != want ||
				(w == 2) != (b >= 0) || lanes > 1 && v.loss != 0 {
				t.Fatal("footprint", c, products, extra, b, lanes, got, want, path)
			}
		}
	}
}

func TestMergeFootprintPrices(t *testing.T) {
	for n, count := 1, 4; n <= 5; n, count = n+1, count*4 {
		c := make([]int, n)
		for z := range count {
			x := z
			for i := range c {
				c[i], x = x%4, x/4
			}
			checkFootprintPrices(t, c, (13*z+11*n+47)%64, z%7)
		}
	}
	for phase := range 64 {
		checkFootprintPrices(t, []int{1, 2, 0, 2, 0, 2, 1}, phase, 0)
	}
	for _, c := range [][]int{
		{2, 3, 2, 1, 2, 0, 2, 1},
		{0, 2, 0, 2, 0, 2, 0, 2, 0, 2, 0},
		{1, 2, 0, 0, 2, 0, 2, 1, 3, 2, 3, 2},
		{1, 17, 1, 0, 9, 0},
	} {
		checkFootprintPrices(t, c, 51, 2)
	}
}

// Exhaust one physical tree by actually packing each possible run
// stream, independently of the footprint model and of the price oracle.
func footprintPackedOracle(p *MergeTree, limit, lanes int) uint64 {
	if limit == 0 {
		limit = linearMax
	}
	a := unpackTape(&p.program)
	c := a.capacities(limit)
	row := make([]int, len(c))
	best := ^uint64(0)
	var visit func(int)
	visit = func(i int) {
		if i != len(c) {
			lo := 1
			if c[i] == 0 {
				lo = 0
			}
			for k := lo; k <= max(1, c[i]); k++ {
				row[i] = k
				visit(i + 1)
			}
			return
		}
		var stats MergeRunStats
		var runs []tapeRun
		for j, k := range row {
			stats.Expanded += max(0, k-1)
			if j == 0 || k != row[j-1] {
				runs = append(runs, tapeRun{arity: int32(k)})
			}
			runs[len(runs)-1].end = int32(j + 1)
		}
		g := unpackTape(&p.program)
		g.capacities(limit)
		stream := g.runStream(runs, &stats, 0)
		q := p.packTape(&g, stream, MergeTapeLayout{Mode: MergeRunTape, Runs: len(runs)})
		q.runs = make([]tapeRun, len(runs))
		copy(q.runs, runs)
		best = min(best, q.RetainedBytes()+8*uint64(lanes)*uint64(q.WorkLen()))
	}
	visit(0)
	return best
}

func TestMergeFootprintPacked(t *testing.T) {
	a := []int64{
		2, 3, 4, 5,
		2, 3, 1, 1,
		0, 0, 0, 0,
		0, 0, 1, 0,
		1, 0, -7, 0,
		0, 0, 0, 0,
		0, 1, 0, 0,
	}
	rng := rand.New(rand.NewPCG(71, 154))
	for _, tr := range []bool{false, true} {
		p, err := CompileMerge(a, 7, 4, MergeOptions{ByRows: tr})
		if err != nil {
			t.Fatal(err)
		}
		for _, limit := range []int{0, 1, 2, 3} {
			for _, lanes := range []int{1, 2, 4, 11} {
				q, z, err := p.FootprintTape(limit, lanes)
				if err != nil {
					t.Fatal(err)
				}
				want := footprintPackedOracle(p, limit, lanes)
				if !z.Exact() || z.TotalBytes != want || z.IndexBytes != q.Stats().IndexBytes ||
					z.RetainedBytes != q.RetainedBytes() || z.WorkWords != lanes*q.WorkLen() ||
					z.WorkBytes != 8*uint64(z.WorkWords) || z.WorkBytes+z.RetainedBytes != want ||
					p.Stats().Additions != q.Stats().Additions || p.TransposeStats().Additions != q.TransposeStats().Additions ||
					p.Stats().Multiplies != q.Stats().Multiplies {
					t.Fatal("packed", tr, limit, lanes, z, want)
				}
				checkArithmetic(t, a, 7, 4, rng, q)
				checkTapePanel(t, a, 7, 4, q, rng)
			}
		}
		for _, width := range []int{1, 2, 3, 4, 5, 8, 25} {
			q, z, err := p.FootprintTapeFor(0, width)
			if err != nil || z.WorkWords != q.WorkLenFor(width) ||
				z.TotalBytes != q.RetainedBytes()+8*uint64(q.WorkLenFor(width)) {
				t.Fatal("panel", tr, width, z, err)
			}
		}
	}
}

func TestMergeFootprintRounding(t *testing.T) {
	// Lengths 1,2,1 followed by copies of the first output. A single
	// retained gate closes two runs, but can require a new bitmap word.
	for _, copies := range []int{0, 60} {
		a := make([]int64, 2*(3+copies))
		for i := 0; i < len(a); i += 2 {
			a[i] = 1
		}
		a[3] = 1
		p, err := CompileMerge(a, len(a)/2, 2, MergeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		index, _, err := p.ByteRunTape(0)
		if err != nil || index.Layout().Named != 1 {
			t.Fatal("index", copies, err)
		}
		for _, lanes := range []int{1, 4} {
			q, z, err := p.FootprintTape(0, lanes)
			want := 0
			if copies == 0 && lanes == 1 {
				want = 1
			}
			if err != nil || !z.Exact() || q.Layout().Named != want ||
				z.TotalBytes > index.RetainedBytes()+8*uint64(lanes*index.WorkLen()) {
				t.Fatal("rounding", copies, lanes, z, err)
			}
		}
	}
}

func TestMergeFootprintThreshold(t *testing.T) {
	c := []int{1, 2, 0, 2, 0, 2, 1}
	var terms []MergeTerm
	for i, count := range c {
		for range count {
			terms = append(terms, MergeTerm{Row: i, Col: len(terms), Value: 1})
		}
	}
	for b := -1; b <= 3; b++ {
		n := 65535 - b
		p, err := CompileMergeSparse(terms, len(c), n, MergeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, lanes := range []int{1, 4} {
			q, z, err := p.FootprintTape(0, lanes)
			if err != nil {
				t.Fatal(err)
			}
			want := footprintOracle(c, n, 0, 3, lanes)
			bounded := lanes == 1 && (b == 1 || b == 2)
			if uint64(z.IndexBytes)+z.WorkBytes != want || !z.Exact() || (z.IndexBits == 16) != (b >= 0) ||
				(z.BudgetStates > 0) != bounded || q.WorkLen() != 1+n+q.Layout().Named {
				t.Fatal("threshold", b, lanes, z, want)
			}
		}
	}
}

// For n peaks separated by single zero rows with a nonzero singleton
// on each end, j selected peaks need at least min(j,n-1) rolled zeros.
// A prefix attains this. Every selected peak eliminates two headers.
func TestMergeFootprintChain(t *testing.T) {
	for _, n := range []int{17, 32, 67, 129} {
		c := make([]int, 2*n+1)
		c[0], c[2*n] = 1, 1
		for i := 1; i < len(c); i += 2 {
			c[i] = 2
		}
		for _, b := range []int{1, n / 3, n / 2, n - 2, n - 1} {
			inputs := 65535 - b
			m := newByteRunModel(c, inputs, 0, n)
			path, states, optimum := m.footprint(1)
			v := m.measure(path)
			got := m.bytes(v, 2) + 8*(1+inputs+v.loss)
			best := maxBandInt
			for j := 0; j <= b; j++ {
				r := 2*n + 2 + j + min(j, n-1)
				best = min(best, 2*r+8*(2*n+1-2*j+(r+63)/64+1+inputs+j))
			}
			// A bitmap boundary can make the unrestricted choice fit.
			if got != best || int(optimum)+8*(1+inputs) != best ||
				v.loss > b || states != 0 && states != 1+min(b, n-b) {
				t.Fatal("chain", n, b, v, got, best, states)
			}
		}
	}
}

func TestMergeFootprintLimits(t *testing.T) {
	var p *MergeTree
	if _, _, e := p.FootprintTape(0, 1); e != ErrShape {
		t.Fatal("nil tree")
	}
	p, err := CompileMerge([]int64{1}, 1, 1, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, shape := range [][2]int{{-1, 1}, {0, 0}, {1, -1}, {0, maxBandInt}} {
		if _, _, e := p.FootprintTape(shape[0], shape[1]); e != ErrShape {
			t.Fatal("shape", shape)
		}
	}
	if _, _, e := p.FootprintTapeFor(0, 0); e != ErrShape {
		t.Fatal("zero width")
	}
}
