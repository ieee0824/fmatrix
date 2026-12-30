package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Call the internal search directly so these checks are independent of
// any public dispatch policy. The other tests' oracles use full groups
// and full pair graphs, with physical zero rows for Arithmetic.
func sparseFixture(t *testing.T, a []int64, m, n int, labels []int, g int, opt Options) *compiler {
	t.Helper()
	w := &compiler{a: a, m: m, n: n, labels: labels, g: g, opt: opt}
	if len(a) != m*n || !w.groupRows() {
		t.Fatal("bad sparse fixture")
	}
	w.keys = make([]uint64, max(m+1, n+1))
	w.tmp = make([]int, len(w.keys))
	w.modeIDs = make([]int, m+1)
	return w
}

// Check BOTH possible signs, not only the winner on chosen tree edges.
// Compare in both directions and repeatedly reuse the heavy indices.
func checkSparsePairs(t *testing.T, w *compiler) {
	t.Helper()
	n, g := w.n, w.g
	a, labels := slices.Clone(w.a), slices.Clone(w.labels)
	if w.opt.Objective == Arithmetic {
		a = append(a, make([]int64, n*g)...)
		if g > 1 {
			for j := range g {
				labels = append(labels, j)
			}
		}
	}
	var s sparseGraph
	root := s.index(w)
	f := sparseFrontier{gain: make([]sparseGain, n+1)}
	f.q.init(root)
	k := make([]int, n+1)
	for u := 1; u <= n; u++ {
		k[u] = oracleCost(a, n, labels, g, 0, u, true)
		if root[u] != w.charge(0, u, k[u]) {
			t.Fatal("wrong root", u, k[u], root[u])
		}
	}
	for u := 1; u <= n; u++ {
		f.q.nodes[u].cost = -1
		s.gather(u, &f)
		f.q.nodes[u].cost = root[u]
		for _, neg := range []bool{false, true} {
			if neg && w.opt.NoSigns {
				continue
			}
			if neg {
				for j := u - 1; j < len(a); j += n {
					a[j] = -a[j]
				}
			}
			for v := 1; v <= n; v++ {
				if u == v {
					continue
				}
				x := f.gain[v]
				gain := 0
				if x.at == u {
					gain = x.plus
					if neg {
						gain = x.minus
					}
				}
				want := oracleCost(a, n, labels, g, u, v, true)
				if got := k[u] + k[v] - gain; got != want {
					t.Fatalf("pair (%d,%d) neg=%v m=%d g=%d opt=%+v got %d want %d", u, v, neg, w.m, g, w.opt, got, want)
				}
			}
			if neg {
				for j := u - 1; j < len(a); j += n {
					a[j] = -a[j]
				}
			}
		}
	}
}

func checkSparsePlan(t *testing.T, w *compiler) Stats {
	t.Helper()
	checkSparsePairs(t, w)
	want := 0
	if w.opt.Objective == Arithmetic {
		want = arithmeticOpt(w.a, w.m, w.n, w.labels, w.g, w.opt.NoSigns)
	} else {
		want = oracleMST(w.a, w.n, w.labels, w.g, w.opt.NoSigns)
	}
	tree := w.sparseTree()
	for _, e := range tree {
		_, d := w.fit(e.u, e.v)
		if e.cost != w.charge(e.u, e.v, d) {
			t.Fatal("inexact retained edge", e, d)
		}
	}
	p := w.emit(tree)
	stats := p.Stats()
	n := uint64(w.n)
	if stats.Price != want || stats.SearchWeight != want || stats.Candidates < n ||
		stats.Candidates > n*(n+1)/2 || w.opt.NoSigns && stats.Negative != 0 {
		t.Fatalf("m=%d n=%d g=%d opt=%+v got %+v want %d", w.m, w.n, w.g, w.opt, stats, want)
	}
	for _, width := range []int{1, 4} {
		x := make([]int64, w.n*width)
		for i := range x {
			x[i] = int64(i*113 - 87)
		}
		x[0] = -1 << 63
		wantY := oracleAx(w.a, x, w.m, w.n, width)
		out := make([]int64, len(wantY))
		if err := p.Mul(out, x, width, make([]int64, p.WorkLen(width))); err != nil || !slices.Equal(out, wantY) {
			t.Fatal("sparse product", w.opt, width, err)
		}
	}
	opt := w.opt
	opt.Search = SparseExact
	pub, err := CompileGroups(w.a, w.m, w.n, w.labels, w.g, opt)
	if err != nil || pub.Stats() != stats {
		t.Fatalf("public dispatch %v %+v", err, stats)
	}
	return stats
}

func TestSparseAgainstCompleteGraph(t *testing.T) {
	r := rand.New(rand.NewPCG(2901, 486))
	for trial := range 108 {
		m, n := 1+r.IntN(19), 1+r.IntN(10)
		g := r.IntN(min(5, m+1))
		if trial%13 == 0 {
			g = m
		}
		var labels []int
		if g > 1 {
			labels = r.Perm(m)
			for i := range labels {
				labels[i] %= g
			}
		}
		a := make([]int64, m*n)
		for col := range n {
			for group := range max(1, g) {
				base := int64(0)
				if trial%3 != 0 {
					base = randomWord(r)
				}
				for row := range m {
					if g > 1 && labels[row] != group {
						continue
					}
					x := base
					if r.IntN(7) <= trial%7 {
						x += randomWord(r)
					}
					a[row*n+col] = x
				}
			}
		}
		if trial%23 == 0 {
			clear(a)
		}
		if trial%11 == 0 && n > 1 {
			for row := range m {
				a[row*n+1] = -a[row*n]
			}
		}
		for _, obj := range []Objective{Residual, Arithmetic} {
			opt := Options{Objective: obj, NoSigns: trial%4 == 0}
			checkSparsePlan(t, sparseFixture(t, a, m, n, labels, g, opt))
		}
	}
}

func TestSparseComplementarySupports(t *testing.T) {
	// No overlapping nonzero positions. A relative shift still
	// saves an entire column, apart from the optional virtual row.
	a := []int64{1, 0, 1, 0, 0, -1, 0, -1}
	for _, obj := range []Objective{Residual, Arithmetic} {
		w := sparseFixture(t, a, 4, 2, nil, 1, Options{NoSigns: true, Objective: obj})
		stats := checkSparsePlan(t, w)
		want := 2
		if obj == Arithmetic {
			want = 7
		}
		if stats.Price != want || stats.Candidates != 3 {
			t.Fatal(obj, stats)
		}
	}
}

func TestSparseSharedSign(t *testing.T) {
	// Each group separately would allow a zero-loss edge.
	// The correct single common sign must pay for one mismatch.
	labels := []int{0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1}
	a := make([]int64, 2*len(labels))
	copy(a, []int64{1, 1, 2, -2})
	for _, obj := range []Objective{Residual, Arithmetic} {
		w := sparseFixture(t, a, len(labels), 2, labels, 2, Options{Objective: obj})
		stats := checkSparsePlan(t, w)
		want := 3
		if obj == Arithmetic {
			want = 7
		}
		if stats.Price != want {
			t.Fatal(obj, stats)
		}
	}
}

// Exercise implicit zeros, dense modal ties, radix (>20 keys),
// restoration of frequencies, and the self-negative word.
func TestSparseHeavyLightModes(t *testing.T) {
	const m, n = 48, 12
	a := make([]int64, m*n)
	for i := range m {
		b := i * n
		a[b] = int64(i % 7)
		a[b+1] = int64(i) << 40
		a[b+2] = int64(i%3) - 1
		a[b+3] = int64(i&1) << 63
		for j := 4; j < n; j++ {
			x := int64(0)
			if j%2 == 1 {
				x = -1 << 63
			}
			if (i+3*j)%m < 12-j%2 {
				x += int64(i%7) + 1
			}
			a[b+j] = x
		}
	}
	for _, obj := range []Objective{Residual, Arithmetic} {
		for _, no := range []bool{true, false} {
			w := sparseFixture(t, a, m, n, nil, 1, Options{Objective: obj, NoSigns: no})
			checkSparsePlan(t, w)
		}
	}
}

func TestSparseDisjointOnlyRoot(t *testing.T) {
	const m, n = 512, 128
	a := make([]int64, m*n)
	for j := range n {
		a[(3*j)*n+j] = int64(j + 1)
	}
	for _, g := range []int{0, 1} {
		for _, obj := range []Objective{Residual, Arithmetic} {
			w := sparseFixture(t, a, m, n, nil, g, Options{Objective: obj})
			p := w.emit(w.sparseTree())
			s := p.Stats()
			if s.Candidates != n || s.RootEdges != n || s.Residuals != n || s.Offsets != 0 ||
				s.Price != w.charge(0, 1, n) {
				t.Fatal(g, obj, s)
			}
		}
	}
}

func TestSparseBucketRewind(t *testing.T) {
	root := []int{0, 51, 77, 18, 77, 51, 2, 92}
	var q sparseQueue
	q.init(root)
	if got := q.pop(); got != (edge{0, 6, 2}) {
		t.Fatal(got)
	}
	// Unlink a middle/tail member, then cross the cursor twice.
	q.decrease(4, 6, 0)
	q.decrease(5, 6, 39)
	if got := q.pop(); got != (edge{6, 4, 0}) {
		t.Fatal(got)
	}
	if got := q.pop(); got != (edge{0, 3, 18}) {
		t.Fatal(got)
	}
	q.decrease(7, 3, 1)
	q.decrease(1, 3, 3)
	for _, want := range []edge{{3, 7, 1}, {3, 1, 3}, {6, 5, 39}, {0, 2, 77}} {
		if got := q.pop(); got != want {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestSparseBadPasses(t *testing.T) {
	for _, mode := range []Search{SparseExact, SparseExact + 1} {
		for _, passes := range []int{0, 1, 2} {
			if mode == SparseExact && passes <= 1 {
				continue
			}
			p, err := Compile([]int64{0}, 1, 1, Options{Search: mode, Passes: passes})
			if p != nil || err != ErrShape {
				t.Fatal(mode, passes)
			}
		}
	}
}
