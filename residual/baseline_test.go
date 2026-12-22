package residual

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Reference dynamic program over all possible values, including a
// fourth symbol that never occurs in the input. No set recurrence.
func costDP(u []float32) int {
	d := [4]int{0, 1000, 1000, 1000}
	for _, x := range u {
		var next [4]int
		for j := range next {
			z := 1000
			for i, old := range d {
				if j != i {
					old++
				}
				z = min(z, old)
			}
			if float32(j) != x {
				z++
			}
			next[j] = z
		}
		d = next
	}
	return slices.Min(d[:])
}

func TestBaselineAllSequences(t *testing.T) {
	var u [10]float32
	var e [10]event
	var tr [10]int
	seen := map[uint32]int{}
	checked := 0
	for m, count := 1, 3; m <= len(u); m, count = m+1, count*3 {
		for code := range count {
			value := code
			for j := range m {
				u[j] = float32(value % 3)
				value /= 3
			}
			clear(seen)
			steps := switches(u[:m], seen, tr[:0])
			ev, ok := emitColumn(e[:0], 0, u[:m], steps)
			if !ok || len(ev) != costDP(u[:m]) {
				t.Fatal(u[:m], steps, ev, costDP(u[:m]))
			}
			var base float32
			for j, x := range u[:m] {
				y := base
				if len(ev) > 0 && ev[0].row == int32(j) {
					y += ev[0].x
					ev = ev[1:]
				} else if len(ev) > 0 && ev[0].row == -int32(j+1) {
					base += ev[0].x
					y = base
					ev = ev[1:]
				}
				if y != x {
					t.Fatal("invalid reconstructed sequence", u[:m], j)
				}
			}
			if len(ev) != 0 {
				t.Fatal("extra entries")
			}
			checked++
		}
	}
	t.Log("optimal sequences", checked)
}

func TestBaselineProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(172, 76))
	for trial := range 100 {
		m, k, n := 1+rng.IntN(58), 1+rng.IntN(47), 1+rng.IntN(64)
		a, b := make([]float32, m*k), make([]float32, k*n)
		for j := range a {
			if j >= k && rng.IntN(5) > 1 {
				a[j] = a[j-k]
			} else {
				a[j] = float32(rng.IntN(9) - 4)
			}
		}
		for j := range b {
			if rng.IntN(4) <= j/n%4 {
				b[j] = float32(rng.IntN(9) - 4)
			}
		}
		p, err := EncodeBaseline(a, m, k)
		if err != nil || p.FallbackColumns() != 0 {
			t.Fatal(err)
		}
		x := make([]float32, m*k)
		p.Unpack(x)
		if !slices.Equal(x, a) {
			t.Fatal("wrong reconstruction")
		}
		h, err := EncodeHybrid(b, k, n)
		if err != nil || !p.ProductGrid(h).Exact() {
			t.Fatal(err, p.ProductGrid(h))
		}
		var direct, diff int64
		for j, w := range h.Weights() {
			for i := range m {
				v := a[i*k+j]
				if v != 0 {
					direct += int64(w)
				}
				if i > 0 {
					v -= a[(i-1)*k+j]
				}
				if v != 0 {
					diff += int64(w)
				}
			}
		}
		if p.Products(h) > min(direct, diff) || p.Bytes() != 8*int64(m+p.Changes()+p.Corrections())+4 {
			t.Fatal("excess work or footprint")
		}
		work, c := make([]float32, n+1), make([]float32, m*n)
		for _, run := range []func(){func() { p.Mul(c, b, work, n) }, func() { p.MulHybrid(c, h, work) }} {
			for i := range c {
				c[i] = float32(math.NaN())
			}
			for i := range work {
				work[i] = 777
			}
			run()
			if work[n] != 777 {
				t.Fatal("scratch overrun")
			}
			for j, v := range c {
				var want float32
				for t := range k {
					want += a[(j/n)*k+t] * b[t*n+j%n]
				}
				if v != want {
					t.Fatal(trial, j, v, want)
				}
			}
			if testing.AllocsPerRun(3, run) != 0 {
				t.Fatal("unexpected allocation")
			}
		}
	}
}

func TestBaselineFallback(t *testing.T) {
	a := []float32{1, 1, 0x1p-30, 1, 1}
	p, err := EncodeBaseline(a, 5, 1)
	if err != nil || p.FallbackColumns() != 1 || p.Corrections() != len(a) || p.Changes() != 0 {
		t.Fatal(err, p)
	}
	x := make([]float32, len(a))
	p.Unpack(x)
	if !slices.Equal(x, a) {
		t.Fatal(x)
	}
	for _, v := range []float32{math.Float32frombits(1 << 31), float32(math.Inf(1)), float32(math.NaN())} {
		if _, err := EncodeBaseline([]float32{v}, 1, 1); err != ErrValue {
			t.Fatal(v, err)
		}
	}
	if _, err := EncodeBaseline(nil, 1, 1); err != ErrShape {
		t.Fatal(err)
	}
	h, _ := EncodeHybrid([]float32{1, 2}, 2, 1)
	for _, bad := range []func(){func() { p.Unpack(nil) }, func() { p.Mul(nil, nil, nil, 4) }, func() { p.Mul(nil, x[:1], nil, 1) }, func() { p.MulHybrid(nil, h, nil) }, func() { p.ProductGrid(h) }, func() { p.Products(h) }} {
		func() {
			defer func() {
				if recover() != ErrShape {
					t.Error("missing shape panic")
				}
			}()
			bad()
		}()
	}
}
