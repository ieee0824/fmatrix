package corner

import (
	"math"
	"math/big"
	"testing"
)

func TestStrataEqualMass(t *testing.T) {
	for h := uint64(1); h <= 71; h++ {
		for n := uint64(1); n <= h; n++ {
			times := make([]int, h)
			var prev uint64
			for i := range n {
				for u := range h {
					j := stratumIndex(i, h, n, u)
					if j != (i*h+u)/n || j < prev || j >= h {
						t.Fatal(i, h, n, u, j)
					}
					prev = j
					times[j]++
				}
			}
			for _, v := range times {
				if v != int(n) {
					t.Fatal(h, n, times)
				}
			}
		}
	}
}

func TestStrataWide(t *testing.T) {
	b := func(x uint64) *big.Int { return new(big.Int).SetUint64(x) }
	for _, h := range []uint64{1<<54 + 3, 1 << 63, math.MaxUint64 - 1} {
		for _, n := range []uint64{1, 2, 255, 4096, 65537, 1<<47 - 1} {
			for _, i := range []uint64{0, n / 2, n - 1} {
				for _, u := range []uint64{0, h / 2, h - 1} {
					v := new(big.Int).Mul(b(i), b(h))
					v.Add(v, b(u))
					v.Div(v, b(n))
					if j := stratumIndex(i, h, n, u); j != v.Uint64() {
						t.Fatal(i, h, n, u, j, v)
					}
				}
			}
		}
	}
}

func TestStratifiedRank(t *testing.T) {
	a, _ := Pack([]int32{1, 1, -1, 1, 1, 0, 2, 3, 3}, 1, 9)
	b, _ := Pack([]int32{2, 1, 1, 0, 2, 2, -1, 1, -2}, 9, 1)
	stats, _ := CountIncidence(a, b)
	p, _ := PrepareStars(a, b)
	exact, _ := p.MulWithRank(make([]int64, 1), make([]StarSlot, p.WorkLen()))
	h := stats.Left + stats.Right
	for n := 1; n <= int(h)+2; n++ {
		var total float64
		// Sweep all offsets in each stratum. The offsets are coupled
		// for this expectation test only, never for variance bounds.
		for u := range h {
			calls := 0
			s, err := StratifiedRank(a, b, n, func(uint64) uint64 { calls++; return u })
			if err != nil || s.Census != (uint64(n) >= h) || s.Draws != min(n, int(h)) {
				t.Fatal(n, s, err)
			}
			if s.Census && (calls != 0 || s.Estimate() != float64(exact)) || !s.Census && calls != n {
				t.Fatal(n, calls, s)
			}
			total += s.Estimate()
		}
		if math.Abs(total-float64(h*exact)) > 1e-10 {
			t.Fatal(n, h, total, exact)
		}
	}
	if _, err := StratifiedRank(a, b, int(h), nil); err != nil {
		t.Fatal(err)
	}
	for invalid := range int(h) - 1 {
		calls := 0
		_, err := StratifiedRank(a, b, int(h)-1, func(uint64) uint64 {
			calls++
			if calls == invalid+1 {
				return h
			}
			return h - 1
		})
		if err != ErrSample {
			t.Fatal(invalid, err)
		}
	}
}
