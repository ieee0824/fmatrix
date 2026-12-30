package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// A center with three symbols and three binary leaves. A prime
// belongs to each of the three unordered leaf pairs. In one case
// the center creates pairwise dependence, in the other it removes it.
func starExample(reverse bool) []int64 {
	center := [9]int64{1, 900, 1, 900, 1, 27000, 1, 1, 30}
	powers := [3]int64{2, 3, 5}
	a := make([]int64, 24*24)
	for i := range 24 {
		for j := range 24 {
			u, v := i/8, j/8
			x := center[u*3+v]
			if reverse {
				x = center[v*3+u]
			}
			for k, p := range powers {
				pair := 7 ^ (1 << k)
				h := bits.OnesCount(uint(pair & j))
				switch v {
				case 1:
					h = 2 - h
				case 2:
					if reverse {
						h = max(h, 2-h)
					}
				}
				h += bits.OnesCount(uint(pair & (i ^ j)))
				for z := 0; z < h; z++ {
					x *= p
				}
			}
			a[i*24+j] = x
		}
	}
	return a
}
func TestStarOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(202, 3))
	for _, rev := range []bool{false, true} {
		a := starExample(rev)
		f := verifyIntegerFactors(t, a, 24, 24)
		if len(f.Axes) != 1 || len(f.Block) != 4 {
			t.Fatal("strict", rev, f.Block)
		}
		cases := checkPlan(t, a, 24, 24, rng)
		if cases != 48 {
			t.Fatal(cases)
		}
		p, err := CompilePlanned(a, 24, 24, OperationsFirst)
		if err != nil {
			t.Fatal(err)
		}
		s, g := p.Stats(), p.Steps()
		if s.Coefficients != 96 || s.IndexBytes != 36 || rev != (g[0].Rows == 3) || rev == (g[3].Rows == 3) {
			t.Fatal(rev, g, s)
		}
		t.Log("reverse", rev, "optimal", g, "coefficients", s.Coefficients, "bytes", 8*s.Coefficients+s.IndexBytes)
	}
}

// A sum of two separable arrays suffices for the reference row,
// but every context of the distinguished axis needs its own table.
// Use exponents per prime to keep every intermediate representable.
func hardRow(h int) []int64 {
	primes := [8]int64{2, 3, 5, 7, 11, 13, 17, 19}
	n := 2 << h
	b := make([]int64, n*n)
	for i := range n {
		for j := range n {
			d, q := i>>h, j>>h
			z := int64(1)
			for k, p := range primes[:h] {
				t, s := i>>k&1, j>>k&1
				e := q*s - d*t + d*(1-q) + t*(1-s)
				if e == 1 {
					z *= p
				} else if e != 0 {
					panic("bad exponent")
				}
			}
			b[i*n+j] = z
		}
	}
	return b
}
func TestEveryContext(t *testing.T) {
	candidates := 0
	for h := 1; h <= 8; h++ {
		n := 2 << h
		a := hardRow(h)
		v, _ := source(a, n, n)
		l := Layout{Height: n, Width: n, Row: make([]int, n), Col: make([]int, n), Axes: make([]Axis, h+1)}
		for i := range n {
			l.Row[i], l.Col[i] = i, i
		}
		for j := range l.Axes {
			l.Axes[j] = Axis{2, 2}
		}
		_, d := strip(v, l)
		p := newPlanner(d, l, n)
		for mask := 0; mask < 1<<(h+1); mask += 2 {
			if p.state(mask) != n || p.catalog.classify(p.old[:n], 2, n/2) != n/2 {
				t.Fatal(h, mask)
			}
			candidates++
		}
		plan, err := CompilePlanned(a, n, n, StorageFirst)
		if err != nil {
			t.Fatal(err)
		}
		worst := 0
		for _, s := range plan.Steps() {
			worst = max(worst, s.StoredTables)
		}
		if worst != n/2 {
			t.Fatal(h, worst)
		}
	}
	t.Log("prefix subsets", candidates)
}
