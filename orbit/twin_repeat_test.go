package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

var twinRepeatPi = []int{2, 20, 11, 18, 5, 13, 34, 3, 8, 30, 4, 27, 26, 31, 19, 16, 29, 22, 37, 25, 36, 1, 14, 28, 23, 38, 6, 32, 39, 9, 17, 21, 10, 0, 12, 24, 7, 15, 33, 35}
var twinRepeatTau = []int{35, 32, 7, 19, 9, 15, 24, 2, 20, 1, 29, 36, 23, 10, 37, 0, 12, 17, 30, 3, 4, 6, 25, 34, 11, 33, 21, 13, 26, 31, 39, 38, 8, 5, 22, 27, 14, 16, 28, 18}

// The generated matrix is all the compiler sees. For powers of two
// the simple permutations are speed/size controls, not distance claims.
func twinRepeatFixture(n int, signed bool) []int64 {
	pi, tau := make([]int, n), make([]int, n)
	for i := range n {
		pi[i], tau[i] = (3*i+5)%n, (7*i+3)%n
	}
	if n == 40 {
		pi, tau = twinRepeatPi, twinRepeatTau
	}
	pos := make([]int, n)
	for j, i := range pi {
		pos[i] = j
	}
	r := n / 2
	a := make([]int64, n*n)
	for i := range n {
		j := (i + r) % n
		a[i*n+i], a[i*n+j] = 1, 1
		if signed && pos[i] > pos[j] {
			a[i*n+i] = -1
		} else if !signed && i >= r {
			a[i*n+i] = 3
		}
	}
	for _, order := range [][]int{pi, tau} {
		for k := 1; k < n; k++ {
			i, p := order[k], order[k-1]
			for j := range n {
				a[i*n+j] += a[p*n+j]
			}
		}
		for k := 1; k < n; k++ {
			j, q := order[k], order[k-1]
			for i := range n {
				a[i*n+j] += a[i*n+q]
			}
		}
	}
	d := make([]int64, n*n)
	for i := range n {
		for j := range n {
			v := a[((3*i+7)%n)*n+(7*j+13)%n]
			if (i+j)%2 != 0 {
				v = -v
			}
			d[i*n+j] = v
		}
	}
	return d
}

func twinRepeatPrice(p *TwinRepeatPlan) int {
	m, a := p.Operations()
	return m + a
}

func twinRepeatCheck(t *testing.T, a []int64, m, n int, p *TwinRepeatPlan, identity bool) {
	t.Helper()
	for _, width := range []int{1, 3} {
		buf := make([]int64, (max(m, n)+1)*width)
		x, y := buf[width:(n+1)*width], buf[:m*width]
		for i := range x {
			x[i] = int64(uint64(i+9) * 0x9e3779b97f4a7c15)
		}
		x[0] = -1 << 63
		want := make([]int64, m*width)
		for i := range m {
			for j := range n {
				for b := range width {
					want[i*width+b] += a[i*n+j] * x[j*width+b]
				}
			}
		}
		work := make([]int64, p.WorkLen(width))
		before := slices.Clone(buf)
		if len(work) != n*width || p.Mul(y, x, width, work[:len(work)-1]) != ErrWork ||
			p.Mul(y, x[:len(x)-1], width, work) != ErrShape ||
			p.Mul(y[:len(y)-1], x, width, work) != ErrShape ||
			p.Mul(y, x, 0, work) != ErrShape || !slices.Equal(buf, before) {
			t.Fatal("invalid call modified input or returned the wrong error")
		}
		if err := p.Mul(y, x, width, work); err != nil || !slices.Equal(y, want) {
			t.Fatalf("overlapping product at %dx%d width %d: %v", m, n, width, err)
		}
	}
	if identity {
		x, y := make([]int64, n*n), make([]int64, m*n)
		for i := range n {
			x[i*n+i] = 1
		}
		if err := p.Mul(y, x, n, make([]int64, p.WorkLen(n))); err != nil || !slices.Equal(a, y) {
			t.Fatalf("identity at %dx%d depth %d: %v", m, n, p.Layers(), err)
		}
	}
	mul, add := p.Operations()
	if p.Rows() != m || p.Cols() != n || add != mul+p.RowLinks()+p.ColLinks() ||
		p.RetainedBytes() < uint64(mul)*16 {
		t.Fatal("plan accounting", m, n, mul, add, p.RowLinks(), p.ColLinks())
	}
}

func TestTwinRepeatSizes(t *testing.T) {
	t.Log("n,signed,max_layers,chosen_layers,terms,transfers,price")
	for _, n := range []int{2, 4, 8, 16, 32, 40, 64, 128, 256} {
		if testing.Short() && n > 40 {
			continue
		}
		for _, signed := range []bool{false, true} {
			a := twinRepeatFixture(n, signed)
			for limit, target := range []int{2 * n * n, 2 * n * n, 8*n - 4, 7*n - 4} {
				x := slices.Clone(a)
				p, err := CompileTwinRepeat(x, n, n, limit)
				if err != nil || p == nil || !slices.Equal(a, x) {
					t.Fatal(n, limit, err)
				}
				clear(x)
				twinRepeatCheck(t, a, n, n, p, n <= 64 || limit >= 2)
				chosen := limit
				if limit <= 1 || n == 2 {
					chosen = 0
				}
				mul, add := p.Operations()
				if p.Layers() != chosen || mul+add != min(2*n*n, target) ||
					chosen == 3 && mul != n || chosen == 2 && mul != 2*n {
					t.Fatalf("n=%d signed=%v cap=%d chosen=%d mul=%d add=%d", n, signed, limit, p.Layers(), mul, add)
				}
				t.Logf("%d,%t,%d,%d,%d,%d,%d", n, signed, limit, p.Layers(), mul, add-mul, mul+add)
			}
		}
	}
}

func TestTwinRepeatDamage(t *testing.T) {
	for _, tc := range []struct{ n, unit, large, many int }{
		{8, 76, 99, 122},
		{16, 142, 226, 356},
		{32, 258, 468, 746},
		{40, 316, 558, 949},
		{64, 492, 898, 2252},
		{128, 940, 1874, 4804},
	} {
		n := tc.n
		for k, want := range []int{tc.unit, tc.large, tc.many} {
			a := twinRepeatFixture(n, false)
			switch k {
			case 0:
				a[2*n+3]++
			case 1:
				a[2*n+3] += 1 << 30
			case 2:
				for i := range n {
					a[i*n+(5*i+1)%n]++
				}
			}
			p, err := CompileTwinRepeat(a, n, n)
			if err != nil || twinRepeatPrice(p) != want {
				t.Fatalf("n=%d damage=%d got=%v err=%v", n, k, p, err)
			}
			twinRepeatCheck(t, a, n, n, p, true)
		}
	}
}

func TestTwinRepeatRectangular(t *testing.T) {
	const m, n = 19, 35
	a := make([]int64, m*n)
	for i := range m {
		for j := range n {
			v := int64((i + 1) * (j + 1))
			if (i+j)%2 != 0 {
				v = -v
			}
			a[i*n+j] = v
		}
	}
	p, err := CompileTwinRepeat(a, m, n)
	if err != nil || p.Layers() != 2 || twinRepeatPrice(p) != 106 {
		t.Fatal(err, p)
	}
	twinRepeatCheck(t, a, m, n, p, true)
}

func TestTwinRepeatOrderAndWrap(t *testing.T) {
	const low int64 = -1 << 63
	a := []int64{
		low, low, 10, 0, // 2^64+10
		-14, 0, 0, 0,
		low, low, 0, 0, // 2^64
		low, low + 1, 0, 0,
		0, 0, 0, 0,
	}
	s := make([]twinRepeatLine, 5)
	for i := range s {
		for j, v := range a[4*i:][:4] {
			if v != 0 {
				s[i].add(j, twinKey(v))
			}
		}
	}
	r := twinRepeatOrder(newTwinWords(5), a, s, 4, 4, 1)
	if !slices.Equal(r.chain.order, []int{4, 1, 3, 2, 0}) {
		t.Fatal("magnitude order", r.chain.order)
	}
	p, err := CompileTwinRepeat(a, 5, 4)
	if err != nil {
		t.Fatal(err)
	}
	twinRepeatCheck(t, a, 5, 4, p, true)
}

func TestTwinRepeatArbitrary(t *testing.T) {
	rng := rand.New(rand.NewPCG(430, 17))
	for trial := range 90 {
		m, n := 1+rng.IntN(12), 1+rng.IntN(13)
		a := make([]int64, m*n)
		direct := 0
		for i := range a {
			switch trial % 4 {
			case 0:
				a[i] = int64(rng.IntN(5) - 2)
			case 1:
				a[i] = int64(rng.Uint64())
			case 2:
				if rng.IntN(5) == 0 {
					a[i] = []int64{1, -1, -1 << 63, 1<<63 - 1}[rng.IntN(4)]
				}
			}
			if a[i] != 0 {
				direct += 2
			}
		}
		last := direct
		for k := 0; k <= 5; k++ {
			p, err := CompileTwinRepeat(a, m, n, k)
			if err != nil || p.Layers() > k || twinRepeatPrice(p) > last || k == 0 && twinRepeatPrice(p) != direct {
				t.Fatal(trial, k, err, last, p)
			}
			last = twinRepeatPrice(p)
			twinRepeatCheck(t, a, m, n, p, true)
		}
	}
}

func TestTwinRepeatShape(t *testing.T) {
	for _, bad := range []struct {
		m, n  int
		depth []int
	}{
		{0, 1, nil}, {1, 0, nil}, {1, 2, nil}, {2, maxElements, nil},
		{1, 1, []int{-1}}, {1, 1, []int{maxElements + 1}}, {1, 1, []int{1, 2}},
	} {
		if p, err := CompileTwinRepeat([]int64{1}, bad.m, bad.n, bad.depth...); err != ErrShape || p != nil {
			t.Fatal(bad, err)
		}
	}
	var p *TwinRepeatPlan
	if p.WorkLen(1) != 0 || p.Mul(nil, nil, 1, nil) != ErrShape || new(TwinRepeatPlan).WorkLen(2) != 0 {
		t.Fatal("nil or empty plan")
	}
}

func TestTwinRepeatDamageEnvelope(t *testing.T) {
	const n = 128
	rng := rand.New(rand.NewPCG(559, 339))
	for trial := range 8 {
		a := twinRepeatFixture(n, trial%2 != 0)
		rows, cols := rng.Perm(n), rng.Perm(n)
		d := make([]int64, n*n)
		for i, k := range rows {
			for j, h := range cols {
				v := a[k*n+h]
				if (i%3 == 1) != (j%7 == 4) {
					v = -v
				}
				d[i*n+j] = v
			}
		}
		h := 1 + trial%3
		for i := range h {
			d[rows[i]*n+cols[i]] = []int64{-1 << 63, 1<<63 - 1, 0}[i]
		}
		p, err := CompileTwinRepeat(d, n, n, 2)
		bound := 8*n - 4 + 36*n*h
		if err != nil || twinRepeatPrice(p) > bound {
			t.Fatal("damaged lexicographic order", trial, bound, p, err)
		}
		twinRepeatCheck(t, d, n, n, p, true)
	}
}
