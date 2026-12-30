package orbit

import (
	"math/rand/v2"
	"testing"
)

// Direct interval intersections, independent of the endpoint identity
// in the proof. Check all pairs of permutations through order 6.
func TestTwinPathIntervalBound(t *testing.T) {
	type interval struct{ lo, hi int }
	type path struct {
		edges  []interval
		excess int
	}
	for n := 1; n <= 6; n++ {
		if testing.Short() && n > 5 {
			break
		}
		var paths []path
		order := make([]int, n)
		for i := range n {
			order[i] = i + 1
		}
		var enumerate func(int)
		enumerate = func(i int) {
			if i == n {
				p := path{edges: make([]interval, n)}
				prev := 0
				for j, x := range order {
					l, h := min(prev, x)+1, max(prev, x)
					p.edges[j] = interval{l, h}
					p.excess += h - l
					prev = x
				}
				paths = append(paths, p)
				return
			}
			for j := i; j < n; j++ {
				order[i], order[j] = order[j], order[i]
				enumerate(i + 1)
				order[i], order[j] = order[j], order[i]
			}
		}
		enumerate(0)
		tight := false
		for _, p := range paths {
			for _, q := range paths {
				count := 0
				for _, x := range p.edges {
					for _, y := range q.edges {
						if x.lo <= y.hi && y.lo <= x.hi {
							count++
						}
					}
				}
				lhs, rhs := 2*(count-n), 3*(p.excess+q.excess)
				if lhs > rhs {
					t.Fatalf("n=%d H=%d p=%v q=%v", n, count, p, q)
				}
				if lhs == rhs && lhs > 0 {
					tight = true
				}
			}
		}
		if n >= 3 && !tight {
			t.Fatal("missing equality", n)
		}
	}
}

// Check both the priced plan and the uncut row seed from the proof.
// Row and column permutations and sign gauges are independent.
func TestTwinPathDamage(t *testing.T) {
	rng := rand.New(rand.NewPCG(290, 2217))
	for rule, constant := range []int{10, 14, 20} {
		for trial := range 36 {
			n := 9 + rng.IntN(38)
			w := make([]int64, n)
			for i, v := range rng.Perm(n) {
				w[i] = int64(v + 1)
				if rule == twinPathAgreement && rng.IntN(2) == 0 {
					w[i] = -w[i]
				}
			}
			if rule == twinPathAgreement {
				w[rng.IntN(n)] = -1 << 63
			}
			b := make([]int64, n*n)
			for i := range n {
				for j := range n {
					b[i*n+j] = w[min(i, j)]
				}
			}
			a := twinPathShuffle(b, n, rng, rule != twinPathPositive)
			k := trial % 7
			for j, id := range rng.Perm(n * n)[:k] {
				switch j % 3 {
				case 0:
					a[id] ^= -1 << 63
				case 1:
					a[id]++
				case 2:
					a[id] ^= int64(rng.Uint64() | 1)
				}
			}
			p, err := CompileTwinPath(a, n, n)
			if err != nil {
				t.Fatal(err)
			}
			checkTwin(t, p, a, n, n, k == 0)
			mul, add := p.Operations()
			if mul+add > 4*n-2+2*constant*k {
				t.Fatal("price", rule, n, k, mul, add)
			}
			_, ra, ca := twinAxes(a, n, n)
			r, _ := twinPathOrder(ra, n)
			c, _ := twinPathOrder(ca, n)
			twinPathCollect(a, n, &r, &c, nil)
			twinPathEvaluate(a, n, &r, &c)
			seed := twinTerms(a, n, n, r.fixedShape(rule), c.bestShape(rule))
			if seed > n+constant*k {
				t.Fatal("seed", rule, n, k, seed)
			}
		}
	}
}

// A transposed grid of matching points breaks the linear damage
// estimate if applied to arbitrary path correspondences. Even a free
// sign and cut fit must retain every highlighted interior rectangle.
func TestTwinPathGridDamage(t *testing.T) {
	const g = 8
	const layers = g * g
	const n = 3 * layers
	a := make([]int64, n*n)
	for i := range n {
		match := i
		if i < layers {
			match = (i%g)*g + i/g
		}
		for j := range n {
			if i > 0 {
				a[i*n+j] = a[(i-1)*n+j]
			}
			if j >= match {
				a[i*n+j]++
			}
		}
	}
	var zigzag []int
	for i := 0; i < g/4; i++ {
		zigzag = append(zigzag, i, g-1-i)
	}
	for i := g / 4; i < 3*g/4; i++ {
		zigzag = append(zigzag, i)
	}
	k := 0
	for pos, id := range zigzag {
		for base := 0; base < layers; base += g {
			i := base + id
			for t := 0; t < g+pos-id; t++ {
				j := n - 1 - t
				a[i*n+j], a[j*n+i] = int64(i+2+t), int64(i+2+t)
				k += 2
			}
		}
	}
	if k != 2*g*g*g {
		t.Fatal("edits", k)
	}
	p, err := CompileTwinPath(a, n, n)
	if err != nil {
		t.Fatal(err)
	}
	checkTwin(t, p, a, n, n, false)
	forced := make([]bool, n)
	for block := g/4 + 1; block < 3*g/4+1; block++ {
		for pos := 1; pos < g/2; pos++ {
			forced[block*g+zigzag[pos]] = true
		}
	}
	hits := 0
	for _, e := range p.terms {
		if forced[e.row] && forced[e.col] {
			hits++
		}
	}
	want := g / 2 * (g/2 - 1)
	if hits != want*want {
		t.Fatal("forced intersections", hits, want*want)
	}
}
