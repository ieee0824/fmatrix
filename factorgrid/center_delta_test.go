package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestCenterDelta(t *testing.T) {
	for p := 0; p <= 12; p++ {
		for q := 0; q <= 12; q++ {
			n := 0
			for s := -2; s <= p+q+3; s++ {
				for i := 0; i <= p; i++ {
					for j := 0; j <= q; j++ {
						if i+j == s {
							n++
						}
					}
				}
				if centerRectangle(p, q, s) != n {
					t.Fatal("rectangle", p, q, s, n)
				}
			}
		}
	}
	rng := rand.New(rand.NewPCG(99, 17))
	for iter := range 1000 {
		p, q, x, y := rng.Uint64(), rng.Uint64(), rng.Uint64(), rng.Uint64()
		switch iter % 10 {
		case 0:
			p, q = ^uint64(0), ^uint64(0)
			x, y = 0, 0
		case 1:
			p, q = 0, 0
			x, y = ^uint64(0), ^uint64(0)
		case 2:
			p, q = 1<<63, 0
			x, y = 0, 1<<63
		case 3:
			p, q = 0, 0
			x, y = 0, 0
		case 4:
			x, y = p, q^1
		}
		u, v := x^p, y^q
		pop := bits.OnesCount64
		c := pop(p & q)
		d := max(pop(u), pop(v))
		f := make([]int64, 1+rng.IntN(65))
		for i := range f {
			f[i] = int64(rng.Uint64())
		}
		o := makeCenterDelta(c, d, f)
		w := u & v
		a, b := pop(w&^(p^q)), pop(w&(p^q))
		z := pop(x&q) + pop(y&p) - 2*c
		value := func(i int) int64 {
			if i < 0 || i >= len(f) {
				return 0
			}
			return f[i]
		}
		if got := o.close(0, 0, z, a, b, 0, d); got != value(pop(x&y)) {
			t.Fatal("full", iter, got)
		}
		m, l := rng.IntN(a+1), rng.IntN(b+1)
		h := m + l
		at := c + z - l
		first, last := rng.IntN(d+1), rng.IntN(d+1)
		if first > last {
			first, last = last, first
		}
		// Independently expand the forward difference at each endpoint.
		get := func(k, j int) int64 {
			var row [65]int64
			for i := 0; i <= k; i++ {
				row[i] = value(at - j + i)
			}
			for i := k; i > 0; i-- {
				for u := range i {
					row[u] = row[u+1] - row[u]
				}
			}
			if (j+l)&1 != 0 {
				return -row[0]
			}
			return row[0]
		}
		if got := o.term(h, l, z); got != get(h, 0) {
			t.Fatal("direct", iter, got)
		}
		var want int64
		var bin [65][65]int64
		bin[0][0] = 1
		for i := 1; i <= d; i++ {
			bin[i][0] = 1
			for j := 1; j <= i; j++ {
				bin[i][j] = bin[i-1][j] + bin[i-1][j-1]
			}
		}
		for i := 0; i <= a-m; i++ {
			for j := 0; j <= b-l; j++ {
				if k := h + i + j; first <= k && k <= last {
					want += bin[a-m][i] * bin[b-l][j] * get(k, j)
				}
			}
		}
		if got := o.close(h, l, z, a-m, b-l, first, last); got != want {
			t.Fatal("partial", iter, h, l, a, b, first, last, got, want)
		}
	}
}

// The prefix can be empty or below the block's minimum. Only the final
// degree is restricted. Test every ordered pair on small cubes.
func TestCenterWindow(t *testing.T) {
	pairs, negative := 0, 0
	pop := func(x int) int { return bits.OnesCount(uint(x)) }
	for _, k := range []int{3, 5, 6, 7} {
		if testing.Short() && k > 5 {
			break
		}
		seed := uint32(19)
		next := func() int { seed = 1664525*seed + 1013904223; return int(seed >> 3) }
		m := 1 << k
		for range 120 {
			p, q := next()&(m-1), next()&(m-1)
			c := pop(p & q)
			f := make([]int64, k+1)
			for i := range f {
				f[i] = int64(next()%47 - 23)
			}
			o := makeCenterDelta(c, k, f)
			suffix := next() & (m - 1)
			for x := range m {
				for y := range m {
					u, v := x^p, y^q
					z := pop(x&q) + pop(y&p) - 2*c
					got := o.term(0, 0, z)
					if c+z < 0 {
						negative++
					}
					for n := 4; n < 8*k; n *= 2 {
						rest := suffix
						if max(pop(u), pop(v)) > n {
							rest = 0
						}
						r := u & v &^ rest
						a, b := pop(u&v&rest&^(p^q)), pop(u&v&rest&(p^q))
						for t0 := r; ; t0 = (t0 - 1) & r {
							got += o.close(pop(t0), pop(t0&(p^q)), z, a, b, n/8+1, n/4)
							if t0 == 0 {
								break
							}
						}
					}
					if got != f[pop(x&y)] {
						t.Fatal(k, x, y, p, q, suffix, got, f[pop(x&y)])
					}
					pairs++
				}
			}
		}
	}
	t.Log("pairs, negative starting indices", pairs, negative)
	if !testing.Short() && (pairs != 2588160 || negative != 129192) {
		t.Fatal(pairs, negative)
	}
}
