package rowsum

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func direct[T Integer](a []T, m, k int, b []int64, n int) []int64 {
	z := make([]int64, m*n)
	for i := range m {
		for j := range k {
			v := int64(a[i*k+j])
			for h := range n {
				z[i*n+h] += v * b[j*n+h]
			}
		}
	}
	return z
}

func auditStream[T word](t *testing.T, p *Matrix, s Stats, c []T) {
	t.Helper()
	want := 2*p.body + p.rows
	if p.inline {
		want += p.rows
	}
	if want != len(c) {
		t.Fatal(p, s)
	}
	adds := 0
	for i := range p.body {
		a, b := c[2*i], c[2*i+1]
		if a == 0 || b == 0 || int(max(a, b)) > p.inputs+i {
			t.Fatal("bad gate", i, a, b)
		}
		adds++
	}
	for j, x := range c[2*p.body:] {
		if int(x) > p.inputs+p.body {
			t.Fatal("bad output", j, x)
		}
		if p.inline && j%2 == 1 && x != 0 {
			adds++
		}
	}
	mul := 0
	for _, v := range p.values {
		if v != 1 {
			mul++
		}
	}
	if adds != s.Additions || mul != s.Multiplies || s.LowerBound > adds || s.LowerBound < 0 || adds > s.DirectAdditions {
		t.Fatal("count mismatch", adds, mul, s)
	}
}

func product[T Integer](t *testing.T, a []T, m, k int, opt Options, rng *rand.Rand) Stats {
	t.Helper()
	keep := slices.Clone(a)
	p, s, err := Compile(a, m, k, opt)
	if err != nil || !slices.Equal(a, keep) {
		t.Fatal(m, k, err)
	}
	if p.inputs > 0 {
		switch {
		case p.code8 != nil:
			auditStream(t, p, s, p.code8)
		case p.code16 != nil:
			auditStream(t, p, s, p.code16)
		default:
			auditStream(t, p, s, p.code32)
		}
	}
	clear(a)
	for _, n := range []int{1, 3, 11} {
		b := make([]int64, k*n)
		for i := range b {
			b[i] = int64(rng.Uint64())
		}
		original := slices.Clone(b)
		expected := direct(keep, m, k, b, n)
		for _, w := range []int{1, 2, n, n + 1} {
			dst := make([]int64, m*n+2)
			work := make([]int64, p.WorkLen(w)+2)
			const guard = 0x11223344
			for i := range dst {
				dst[i] = guard
			}
			for i := range work {
				work[i] = guard
			}
			z := dst[1 : len(dst)-1]
			err = p.Mul(z, b, n, work[1:len(work)-1])
			if err != nil || !slices.Equal(z, expected) || !slices.Equal(b, original) ||
				dst[0] != guard || dst[len(dst)-1] != guard || work[0] != guard || work[len(work)-1] != guard {
				t.Fatal(m, k, n, w, opt, s, err)
			}
		}
	}
	return s
}

func TestProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 837))
	product(t, []int8{0, 0, 0, 0}, 2, 2, Options{}, rng)
	product(t, []uint64{0, math.MaxUint64, math.MaxInt64, 1, 1, math.MaxUint64}, 2, 3, Options{}, rng)
	for trial := range 700 {
		m, k := 1+rng.IntN(41), 1+rng.IntN(37)
		a := make([]int8, m*k)
		z := []int{1, 2, 5, 13}[trial%4]
		density := rng.IntN(100) + 1
		for i := range a {
			if rng.IntN(100) < density {
				v := int8(1 + rng.IntN(z))
				if z > 1 && rng.IntN(2) != 0 {
					v = -v
				}
				a[i] = v
			}
		}
		for i := 1; i < m; i++ {
			if rng.IntN(8) == 0 {
				copy(a[i*k:], a[(i-1)*k:i*k])
			}
		}
		product(t, a, m, k, Options{WedgeBudget: []int64{-1, 0, 1000000}[trial%3]}, rng)
	}
}

func TestStreamWidths(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 834))
	for _, m := range []int{255, 256, 65535, 65536} {
		a := make([]int, m)
		for j := range a {
			a[j] = j + 1
		}
		p, _, err := Compile(a, m, 1, Options{})
		if err != nil || p.PayloadBytes() != uint64(m*(12+width(m))) {
			t.Fatal(err, m, p.PayloadBytes())
		}
		product(t, a, m, 1, Options{}, rng)
	}
}

func TestInputsAndAllocations(t *testing.T) {
	if _, _, err := Compile([]int8{}, 1, 0, Options{}); err != ErrShape {
		t.Fatal(err)
	}
	if _, _, err := Compile([]int8{0}, math.MaxInt, math.MaxInt, Options{}); err != ErrShape {
		t.Fatal(err)
	}
	p, _, err := Compile([]uint8{1, 2, 3, 4, 0, 2}, 2, 3, Options{})
	if err != nil {
		t.Fatal(err)
	}
	b := []int64{0, 1, 2, 3, 4, 5}
	z := make([]int64, 4)
	w := make([]int64, p.WorkLen(1))
	if p.WorkLen(math.MaxInt) != -1 || p.WorkLen(0) != -1 || p.Mul(z, b, 2, w[:len(w)-1]) != ErrWork ||
		p.Mul(z[:2], b, 2, w) != ErrShape || p.Mul(z, b[:5], 2, w) != ErrShape {
		t.Fatal("guards")
	}
	if alloc := testing.AllocsPerRun(50, func() {
		b[0]++
		if p.Mul(z, b, 2, w) != nil {
			panic("mul")
		}
	}); alloc != 0 {
		t.Fatal("allocation", alloc)
	}
}
