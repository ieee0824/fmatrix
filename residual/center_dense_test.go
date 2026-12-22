package residual

import (
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestDenseCenter(t *testing.T) {
	rng := rand.New(rand.NewPCG(6035, 1788))
	all := Budget{math.MaxInt64, math.MaxInt64}
	for trial := range 175 {
		m, k, n := 1+rng.IntN(127), 1+rng.IntN(109), 1+rng.IntN(147)
		a, b := make([]float32, m*k), make([]float32, k*n)
		for axis := range k {
			for side, h := range []int{m, n} {
				center := float32(rng.IntN(7)-3) / 8
				shift := rng.IntN(h)
				for i := range h {
					v := center
					if (i+shift)%h%4 == 0 && h >= 5 && rng.IntN(3) != 0 {
						// Never create adjacent exceptions across the boundary.
						if (i+shift)%h < h-1 {
							v += 0.5
						}
					}
					if side == 0 {
						a[i*k+axis] = v
					} else {
						b[axis*n+i] = v
					}
				}
			}
		}
		if trial%13 == 0 {
			clear(a)
		}
		if trial%17 == 0 {
			clear(b)
		}
		p := must(t, a, b, m, k, n, Options{})
		full, err := p.Center(math.MaxInt64)
		q, ok := TryCentered(a, b, m, k, n, all)
		if err != nil || !ok {
			t.Fatal(trial, m, k, n, err)
		}
		if full.Products() != q.Products() || full.Bytes() != q.Bytes() || !q.ConstantRight() || q.ScratchWords() != 0 || q.FallbackColumns() != 0 {
			t.Fatal(trial, full.Products(), q.Products())
		}
		x, y := make([]float32, len(a)), make([]float32, len(b))
		q.Unpack(x, y)
		if !slices.Equal(x, a) || !slices.Equal(y, b) {
			t.Fatal("incorrect input")
		}
		c, d := make([]float32, m*n), make([]float32, m*n)
		p.Mul(c)
		q.Mul(d, make([]float32, q.WorkFloats()), nil)
		if !slices.Equal(c, d) {
			t.Fatal("incorrect product")
		}
		lc, lp, rc, rp := q.Counts()
		num := int64(lc + lp + rc + rp)
		if num > 1 {
			if _, ok := TryCentered(a, b, m, k, n, Budget{num - 1, math.MaxInt64}); ok {
				t.Fatal("event cap")
			}
		}
		if q.Products() > 1 {
			if _, ok := TryCentered(a, b, m, k, n, Budget{math.MaxInt64, q.Products() - 1}); ok {
				t.Fatal("product cap")
			}
		}
	}
}

func TestCenterAcceptOnlyOptimum(t *testing.T) {
	var count int
	for n, inputs := 1, 3; n <= 8; n, inputs = n+1, inputs*3 {
		x := make([]float32, n)
		for code := range inputs {
			z := code
			for j := range x {
				x[j] = float32(z % 3)
				z /= 3
			}
			q, ok := TryCentered(x, x, n, 1, n, Budget{math.MaxInt64, math.MaxInt64})
			if !ok {
				if 2*constantCost(x) < n+1 {
					t.Fatal("missed a strict majority", x)
				}
				continue
			}
			count++
			opt := constantCost(x)
			if q.Products() != int64(opt*opt) {
				t.Fatal(x, opt, q.Products())
			}
		}
	}
	t.Log("verified constant modes", count)
}

func TestCenterDeclines(t *testing.T) {
	const m, k, n = 71, 39, 67
	all := Budget{math.MaxInt64, math.MaxInt64}
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i := range a {
		a[i] = 1
	}
	for i := range b {
		b[i] = 2
	}
	if _, ok := TryCentered(a, b, m, k, n, Budget{}); !ok {
		t.Fatal("expected acceptance")
	}
	for _, x := range [][]float32{a, b} {
		for _, pos := range []int{0, 1, 15, 16, 31, 32, 33, 44, len(x) - 1} {
			save := x[pos]
			for _, bad := range []float32{math.Float32frombits(1 << 31), float32(math.NaN()), float32(math.Inf(-1)), 0x1p-50} {
				x[pos] = bad
				if _, ok := TryCentered(a, b, m, k, n, all); ok {
					t.Fatal("missed invalid value", bad, pos)
				}
			}
			x[pos] = save
		}
	}
	for i := range a {
		a[i] = 0x1p-100
	}
	for i := range b {
		b[i] = 0x1p-100
	}
	if _, ok := TryCentered(a, b, m, k, n, all); ok {
		t.Fatal("uncertified product accepted")
	}
}

func TestCenterRationals(t *testing.T) {
	rng := rand.New(rand.NewPCG(6512, 87125))
	exps := []int{-149, -147, -128, -60, -19, -4, 0, 2, 25, 63, 91, 121}
	var accepted, easy int
	for trial := range 1200 {
		m, k, n := 5+rng.IntN(4), 1+rng.IntN(5), 5+rng.IntN(5)
		a, b, c := make([]float32, m*k), make([]float32, k*n), make([]float32, m*n)
		for side, x := range [][]float32{a, b} {
			e := exps[rng.IntN(len(exps))]
			for t := range k {
				h, stride, start := m, k, t
				if side == 1 {
					h, stride, start = n, 1, t*n
				}
				if rng.IntN(7) == 0 {
					e = exps[rng.IntN(len(exps))]
				}
				v := float32(math.Ldexp(float64(rng.IntN(23)-11), e))
				for i := range h {
					x[start+i*stride] = v
				}
				if rng.IntN(7) != 0 {
					x[start+rng.IntN(h)*stride] = float32(math.Ldexp(float64(rng.IntN(23)-11), e))
				}
			}
		}
		q, ok := TryCentered(a, b, m, k, n, Budget{math.MaxInt64, math.MaxInt64})
		if !ok {
			continue
		}
		accepted++
		var width uint32
		for i, mid := range q.left.split {
			width = max(width, q.left.offset[i+1]-mid)
		}
		if q.fixedGrid(width).Exact() {
			easy++
		}
		q.Mul(c, make([]float32, q.WorkFloats()), nil)
		for i, v := range c {
			var sum big.Rat
			for h := range k {
				var x, y big.Rat
				x.SetFloat64(float64(a[i/n*k+h]))
				y.SetFloat64(float64(b[h*n+i%n]))
				sum.Add(&sum, x.Mul(&x, &y))
			}
			got := new(big.Rat).SetFloat64(float64(v))
			if got == nil || sum.Cmp(got) != 0 {
				t.Fatal(trial, i, v, sum.String())
			}
		}
	}
	if easy < 200 {
		t.Fatal("insufficient coverage", easy)
	}
	t.Log("exact", accepted, "fixed bound", easy)
}
