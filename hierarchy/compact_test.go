//go:build exhaustive

package hierarchy

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Use the same two choices per local position in every leaf.
// No child identifier appears in the product.
type primeLists struct {
	leaf [2][64]int64
	tags map[int][]int64
}

func smallLists() primeLists {
	c := primeLists{tags: map[int][]int64{}}
	filled := 0
	for p := 3; p < 3600; p += 2 {
		prime := true
		for u := 3; u*u <= p; u += 2 {
			if p%u == 0 {
				prime = false
				break
			}
		}
		if !prime {
			continue
		}
		switch {
		case 150 < p && p <= 300:
			c.tags[8] = append(c.tags[8], int64(p))
		case p > 1800:
			c.tags[64] = append(c.tags[64], int64(p))
		case filled < 128:
			c.leaf[filled/64][filled%64] = int64(p)
			filled++
		}
	}
	if filled != 128 || len(c.tags[8]) < 24 || len(c.tags[64]) < 192 {
		panic("prime pool")
	}
	return c
}

func (c primeLists) generate(n int, choice func() int) []int64 {
	a := make([]int64, n*n)
	if n == 8 {
		for i := range a {
			a[i] = c.leaf[choice()][i]
			if i/8 != i%8 {
				a[i] *= 2
			}
		}
		return a
	}
	b := int(math.Sqrt(float64(n)))
	d := make([][]int64, 2*b)
	for t := range d {
		d[t] = c.generate(b, choice)
	}
	m, tags := b/2, c.tags[b]
	tr := func(i, j int) int64 {
		if i%m == j%m {
			return 2 * tags[m+j%m]
		}
		return tags[j%m]
	}
	for r := range n {
		i, p := r/b, r%b
		for s := range n {
			j, q := s/b, s%b
			var v, child int64
			if i/m == j/m {
				v = tags[b+(i+q)%b] * tr(i, j)
				child = d[i][p*b+q]
			} else {
				v = 2 * tags[2*b+(j+p)%b] * tr(j, i)
				child = d[b+j][p*b+q]
			}
			if child > math.MaxInt64/v {
				panic("coefficient range")
			}
			a[r*n+s] = v * child
		}
	}
	return a
}

func TestCompactTags(t *testing.T) {
	c := smallLists()
	rng := rand.New(rand.NewPCG(141, 128))
	for _, n := range []int{64, 64, 64, 4096} {
		count := 0
		a := c.generate(n, func() int { count++; return rng.IntN(2) })
		b := int(math.Sqrt(float64(n)))
		if n == 64 {
			for _, v := range []view{{a, n, false}, {a, n, true}} {
				all := serial(n)
				for r := range n {
					for s := range r {
						g := r / (n / 2)
						if v.transposed {
							g ^= 1
						}
						var want []int
						if r/b == s/b {
							want = all[g*n/2:][:n/2]
						} else if r/(n/2) == s/(n/2) && r%b == s%b {
							want = all[(1-g)*n/2:][:n/2]
						}
						h := v.sweep(r, s, b/2, all)
						if !slices.Equal(h.heavy, want) {
							t.Fatal("weak table", r, s, v.transposed)
						}
					}
				}
			}
		}
		odd := make([]int64, len(a))
		for i, v := range a {
			odd[i] = v >> bits.TrailingZeros64(uint64(v))
		}
		slices.Sort(odd)
		if odd[0] <= 0 || len(slices.Compact(odd)) != len(a) {
			t.Fatal("odd parts", n)
		}
		rows, cols := rng.Perm(n), rng.Perm(n)
		for i, r := range rows {
			for j, s := range cols {
				odd[i*n+j] = a[r*n+s]
			}
		}
		if !fullModTwo(odd, n) {
			t.Fatal("singular", n)
		}
		a = odd
		p, err := CompileWith(a, n, Options{Search: Minors})
		if err != nil {
			t.Fatal(err)
		}
		s := p.Stats()
		levels := 1
		if n == 4096 {
			levels = 2
		}
		t.Log("n", n, "leaf coordinates", count, "upper coefficient", slices.Max(a), "stats", s)
		mult := count + 4*n*((1<<levels)-1)
		if count != 8*n*(1<<levels) || s.Leaves*64 != count || s.Levels != levels || s.Multiplies != mult || s.Additions != mult-n-s.Transfers {
			t.Fatal("budget", s)
		}
		check(t, a, p, 1, false)
		check(t, a, p, 4, false)
	}
}
