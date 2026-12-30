package factorgrid

import (
	"math"
	"math/rand/v2"
	"testing"
)

func copyLabels(rng *rand.Rand, k, extra int) []int {
	z := rng.Perm(k + extra)
	for i, x := range z {
		if x >= k {
			z[i] = rng.IntN(k)
		}
	}
	return z
}

func TestPairDirected(t *testing.T) {
	// Every assignment of lengths 1 and 3 to the directed edges.
	// In particular, multiple shortest paths are allowed.
	rng := rand.New(rand.NewPCG(228, 5))
	for mask := range 1 << 12 {
		var d [4][4]int
		z := mask
		for i := range d {
			for j := range d {
				if i == j {
					continue
				}
				d[i][j] = 1 + 2*(z&1)
				z >>= 1
			}
		}
		for x := range d {
			for i := range d {
				for j := range d {
					d[i][j] = min(d[i][j], d[i][x]+d[x][j])
				}
			}
		}
		r, c := copyLabels(rng, 4, mask%5), copyLabels(rng, 4, (mask>>4)%6)
		m, n := len(r), len(c)
		a := make([]int64, m*n)
		for i, x := range r {
			for j, y := range c {
				val := int64((i+1)*(2*j+1)) << d[x][y]
				if (i+j)&1 != 0 {
					val = -val
				}
				a[i*n+j] = val
			}
		}
		v, _ := source(a, m, n)
		p, ok := v.pairMetric()
		if !ok || len(p.rr) != 4 || p.rr[0] != 0 {
			t.Fatal(mask, p)
		}
		for i, x := range r {
			id := p.row[i]
			if r[p.rr[id]] != x || c[p.cc[id]] != x {
				t.Fatal("row", mask, i)
			}
			count := 0
			for y := range d {
				if d[r[0]][y] == d[r[0]][x]+d[x][y] {
					count++
				}
			}
			if p.count[id] != count {
				t.Fatal("count", mask, i, count, p.count)
			}
		}
		for j, y := range c {
			if r[p.rr[p.col[j]]] != y {
				t.Fatal("column", mask, j)
			}
		}
	}
}

func TestMetricLargeRatios(t *testing.T) {
	v, _ := source([]int64{math.MinInt64, -1, -1, math.MinInt64}, 2, 2)
	p, ok := v.pairMetric()
	if !ok || p.col[0] != 1 || p.col[1] != 0 {
		t.Fatal(p)
	}
	v, _ = source([]int64{1, 1, 1, 1, 2, 2, 2, 1, 1}, 3, 3)
	if _, ok := v.pairMetric(); ok {
		t.Fatal("no bijection")
	}
}
