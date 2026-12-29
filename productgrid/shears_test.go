package productgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// A schedule for the integer reduction to products of binary shears.
// The tests evaluate these shears directly. They do not implement the
// asymptotic arithmetic circuits for the binary zeta transform.
type pairStep struct{ dst, src int }
type level struct {
	pairs [][]pairStep
	sign  int64
}

func schedules(t *testing.T, f []Axis) []level {
	H := 0
	for _, a := range f {
		H = max(H, bits.Len(uint(a.Width-1)))
	}
	var out []level
	for _, sgn := range []int64{1, -1} {
		for k := range H {
			h := k
			if sgn < 0 {
				h = H - 1 - k
			}
			v := level{make([][]pairStep, len(f)), sgn}
			for i, g := range f {
				p := 1 << h
				for j := 0; j+p < g.Width; j += 2 * p {
					if sgn > 0 || j > 0 {
						v.pairs[i] = append(v.pairs[i], pairStep{j, j + p})
					}
				}
				n := (g.Width + p - 1) / (2 * p)
				if sgn > 0 && len(v.pairs[i]) != n || 2*len(v.pairs[i])*p > 2*g.Width {
					t.Fatal("participation", f, i, h)
				}
			}
			out = append(out, v)
		}
	}
	return out
}

// mode=0 for L^-1, mode=1 for U, mode=2 for L.
func sweep(a []int64, f []Axis, levels []level, mode int) {
	for i := range levels {
		if mode == 2 {
			i = len(levels) - 1 - i
		}
		v := levels[i]
		sgn := v.sign
		if mode == 0 {
			sgn = -sgn
		}
		step := 1
		for h, g := range f {
			block := step * g.Width
			for _, e := range v.pairs[h] {
				dst, src := step*e.dst, step*e.src
				if mode != 1 {
					dst, src = src, dst
				}
				for x := 0; x < len(a); x += block {
					for r := x; r < x+step; r++ {
						a[r+dst] += sgn * a[r+src]
					}
				}
			}
			step = block
		}
	}
}
func reduced(t *testing.T, x []int64, f []Axis) []int64 {
	v := slices.Clone(x)
	levels := schedules(t, f)
	for mode := range 3 {
		sweep(v, f, levels, mode)
		if mode == 2 {
			break
		}
		for i := range v {
			z := i
			for _, g := range f {
				if mode == 0 && z%g.Width == 0 {
					v[i] *= int64(g.Width) + g.Delta
				}
				if mode == 1 && z%g.Width != 0 {
					v[i] *= g.Delta
				}
				z /= g.Width
			}
		}
	}
	return v
}

func TestShears(t *testing.T) {
	rng := rand.New(rand.NewPCG(2718, 1881))
	for b := 2; b <= 129; b++ {
		f := []Axis{{b, 1 + int64(b%17)}}
		x := make([]int64, b)
		var s int64
		for i := range x {
			x[i] = int64(rng.Uint64())
			s += x[i]
		}
		y := reduced(t, x, f)
		for i := range x {
			if y[i] != s+x[i]*f[0].Delta {
				t.Fatal(b, i)
			}
		}
	}
	for _, axes := range [][]Axis{
		{{2, 2}, {3, 7}, {5, 1}}, {{7, 9}, {3, 2}, {2, 5}, {5, 1}}, {{2, 1}, {2, 1}, {2, 3}, {2, 5}, {2, 7}},
	} {
		n := 1
		for _, a := range axes {
			n *= a.Width
		}
		x := make([]int64, n)
		for i := range x {
			x[i] = int64(rng.Uint64())
		}
		y := reduced(t, x, axes)
		for i := range y {
			var s int64
			for j, v := range x {
				u, w := i, j
				for _, a := range axes {
					if u%a.Width == w%a.Width {
						v *= 1 + a.Delta
					}
					u /= a.Width
					w /= a.Width
				}
				s += v
			}
			if s != y[i] {
				t.Fatal(axes, i)
			}
		}
	}
}
