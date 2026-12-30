package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Directly count agreements per possible shift. This oracle uses
// neither pivoting nor the production majority and sort routines.
func oracleCost(a []int64, n int, groups []int, g, u, v int, noSigns bool) int {
	best := len(a) / n
	for _, sign := range []int64{1, -1} {
		if sign < 0 && noSigns {
			continue
		}
		miss := 0
		for label := 0; label < max(1, g); label++ {
			hist := make(map[uint64]int)
			size, hits := 0, 0
			for j := 0; j < len(a); j += n {
				if g > 1 && groups[j/n] != label {
					continue
				}
				var d uint64
				if v != 0 {
					d = uint64(a[j+v-1])
				}
				if u != 0 {
					d -= uint64(sign) * uint64(a[j+u-1])
				}
				size++
				if g != 0 || d == 0 {
					hist[d]++
					hits = max(hits, hist[d])
				}
			}
			miss += size - hits
		}
		best = min(best, miss)
	}
	return best
}

// At each threshold t<m count the components of the full graph
// minus one. Their sum is the optimum spanning-tree weight.
func oracleMST(a []int64, n int, group []int, g int, noSigns bool) int {
	d := make([][]int, n+1)
	for i := range d {
		d[i] = make([]int, n+1)
		for j := 0; j < i; j++ {
			d[i][j] = oracleCost(a, n, group, g, i, j, noSigns)
			d[j][i] = d[i][j]
		}
	}
	total := 0
	for k := 0; k < len(a)/n; k++ {
		seen := make([]bool, n+1)
		var visit func(int)
		visit = func(i int) {
			seen[i] = true
			for j, c := range d[i] {
				if c <= k && !seen[j] {
					visit(j)
				}
			}
		}
		for j := range d {
			if !seen[j] {
				if j > 0 {
					total++
				}
				visit(j)
			}
		}
	}
	return total
}

func oracleAx(a, x []int64, m, n, r int) []int64 {
	out := make([]int64, m*r)
	for i := range m {
		for j := range r {
			var value uint64
			for t := range n {
				value += uint64(a[i*n+t]) * uint64(x[t*r+j])
			}
			out[i*r+j] = int64(value)
		}
	}
	return out
}

func randomWord(r *rand.Rand) int64 {
	vals := []int64{0, 0, 0, 1, -1, 2, 3, -1 << 63, 1<<63 - 1, 1 << 62, -(1 << 62)}
	if r.IntN(6) == 0 {
		return int64(r.Uint64())
	}
	return vals[r.IntN(len(vals))]
}

func TestMatchesExhaustiveEdgeFits(t *testing.T) {
	r := rand.New(rand.NewPCG(154, 188))
	for trial := range 220 {
		m, n := 1+r.IntN(14), 1+r.IntN(10)
		if trial%21 == 0 {
			m = 32 + r.IntN(12)
			n = 21 + r.IntN(9)
		}
		g := r.IntN(min(5, m+1))
		var labels []int
		if g >= 2 {
			labels = r.Perm(m)
			for j := range labels {
				labels[j] %= g
			}
		}
		a := make([]int64, m*n)
		for i := range a {
			a[i] = randomWord(r)
		}
		if trial%17 == 0 {
			clear(a)
		}
		no := trial%3 == 0
		opt := oracleMST(a, n, labels, g, no)
		for _, mode := range []Search{Exact, Complete, Neighbors, Refit} {
			passes := 3
			if mode == Exact {
				passes = 1
			}
			options := Options{Search: mode, Passes: passes, Seed: uint64(trial), NoSigns: no}
			data := slices.Clone(a)
			group := slices.Clone(labels)
			p, err := CompileGroups(data, m, n, group, g, options)
			if err != nil {
				t.Fatal(err)
			}
			clear(data)
			clear(group)
			if p.Rows() != m || p.Cols() != n || p.Groups() != g || p.RetainedBytes() == 0 {
				t.Fatal("layout")
			}
			s := p.Stats()
			visits := n * passes
			if mode >= Complete {
				visits = visits * (n + 1) / 2
			}
			if s.Candidates != uint64(visits) || s.Residuals < opt || s.Residuals > s.SearchWeight ||
				mode == Exact && s.Residuals != opt || (mode == Exact || mode == Refit) && s.Residuals != s.SearchWeight ||
				no && s.Negative != 0 {
				t.Fatalf("trial %d mode %d got %+v optimum %d", trial, mode, s, opt)
			}
			for _, width := range []int{1, 2, 4, 7} {
				x := make([]int64, n*width)
				for i := range x {
					x[i] = randomWord(r)
				}
				want := oracleAx(a, x, m, n, width)
				// Exercise partly overlapping x and y. Reuse dirty scratch.
				buf := make([]int64, max(len(want), 1+len(x)))
				work := make([]int64, p.WorkLen(width))
				for j := range work {
					work[j] = 37
				}
				copy(buf[1:], x)
				out := buf[:len(want)]
				if err := p.Mul(out, buf[1:1+len(x)], width, work); err != nil || !slices.Equal(out, want) {
					t.Fatalf("trial %d mode %d got %v want %v err %v", trial, mode, out, want, err)
				}
			}
		}
	}
}

func TestShapeAndScratch(t *testing.T) {
	a := []int64{2, 4, 6, 11, 13, 17}
	for _, q := range []struct {
		m, n, g int
		labels  []int
		opt     Options
	}{
		{0, 3, 1, nil, Options{}}, {2, 2, 1, nil, Options{}}, {2, 3, 3, nil, Options{}},
		{2, 3, -1, nil, Options{}}, {2, 3, 0, []int{0, 0}, Options{}},
		{2, 3, 2, nil, Options{}}, {2, 3, 2, []int{0, -1}, Options{}}, {2, 3, 2, []int{1, 1}, Options{}},
		{2, 3, 2, []int{0, 2}, Options{}}, {2, 3, 1, nil, Options{Passes: -1}},
		{2, 3, 1, nil, Options{Search: Exact, Passes: 2}}, {2, 3, 1, nil, Options{Search: 255}},
	} {
		if p, e := CompileGroups(a, q.m, q.n, q.labels, q.g, q.opt); p != nil || e != ErrShape {
			t.Fatal(q, p, e)
		}
	}
	p, e := Compile(a, 2, 3, Options{})
	if e != nil || p.WorkLen(-1) != 0 || p.WorkLen(maxElements) != 0 || p.Stats().Candidates != 6 {
		t.Fatal(p, e)
	}
	y, x := []int64{71, 73}, []int64{1, 2, 3}
	work := make([]int64, p.WorkLen(1))
	if p.Mul(y, x[:2], 1, work) != ErrShape || p.Mul(y, x, 0, work) != ErrShape ||
		p.Mul(y, x, 1, work[:len(work)-1]) != ErrWork || p.Mul(y[:1], x, 1, work) != ErrShape {
		t.Fatal("bad shape accepted")
	}
	if !slices.Equal(y, []int64{71, 73}) {
		t.Fatal("early write")
	}
	if n := testing.AllocsPerRun(37, func() {
		if p.Mul(y, x, 1, work) != nil {
			panic("product")
		}
	}); n != 0 {
		t.Fatal("allocations", n)
	}
	if y[0] != 28 || y[1] != 88 {
		t.Fatal(y)
	}
}

func TestRepeatedFitsOnlyImprove(t *testing.T) {
	r := rand.New(rand.NewPCG(903, 41))
	for trial := range 24 {
		const m, n = 31, 43
		a := make([]int64, m*n)
		for i := range a {
			a[i] = int64(r.IntN(9) - 4)
		}
		best, err := Compile(a, m, n, Options{Search: Exact})
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []Search{Neighbors, Refit, Complete} {
			prev := m * n
			for k := 1; k <= 5; k++ {
				p, e := Compile(a, m, n, Options{Search: mode, Seed: uint64(trial), Passes: k})
				if e != nil {
					t.Fatal(e)
				}
				s := p.Stats()
				if s.SearchWeight > prev || s.Residuals < best.Stats().Residuals {
					t.Fatal("weights", mode, k, prev, s)
				}
				prev = s.SearchWeight
			}
		}
	}
}

func TestBoundaryWorkspace(t *testing.T) {
	// No giant allocation is required to check the additive term.
	for _, p := range []*Plan{
		{n: maxElements, m: 1, g: 1, stat: Stats{Offsets: 1}},
		{m: maxElements, n: 1, g: maxElements, stat: Stats{Offsets: 1}},
	} {
		if p.WorkLen(1) != maxElements+1 || p.WorkLen(2) != 0 {
			t.Fatal("workspace rejected or wrapped")
		}
	}
}
