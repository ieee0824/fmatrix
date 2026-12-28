package indexpanel

import (
	"bytes"
	"testing"

	"fmatrix/internal/arbor"
)

func TestGateSelection(t *testing.T) {
	// Equal mean 4, unequal remainders. Include the strict boundary
	// 4Q=2R+m, and every length from 0 through 128.
	samples := [][]int{{4, 4}, {3, 5}, {2, 6}, {0, 8}, {1, 5, 5, 5}, {2, 4, 4, 6},
		{1, 1, 1, 1, 4, 8, 8, 8}, {1, 1, 1, 1, 6, 6, 8, 8}, {1, 1, 1, 1, 6, 6, 6, 10}}
	for i := range 129 {
		samples = append(samples, []int{i})
	}
	for _, lens := range samples {
		m := len(lens)
		a := make([]int8, 128*m)
		var r arbor.Recipe
		q, tail, total := 0, 0, 0
		for i, n := range lens {
			for j := 0; j < n; j++ {
				a[128*i+j] = 1
			}
			q += n / 4
			tail += n % 4
			total += n
		}
		p, err := PackArbor(a, m, 128, ArborCenter, &r)
		if err != nil {
			t.Fatal(err)
		}
		raw := bytes.Clone(p.data)
		want, err := PackQuads(a, m, 128, QuadsPrime, &r)
		if err != nil {
			t.Fatal(err)
		}
		for i, prime := range [...]bool{total >= 4*m, 4*q > 2*tail+m} {
			plan, wide, e := p.GatePrime(i == 1)
			if e != nil || prime != wide || (plan != nil) != wide || !bytes.Equal(p.data, raw) {
				t.Fatal(lens, i, prime, wide, e)
			}
			if wide && (!bytes.Equal(want.data, plan.data) || plan.mode != QuadsPrime) {
				t.Fatal("repacked", lens)
			}
		}
	}
	for _, p := range []*Arbor{nil, {}, {mode: ArborCenter, k: 127, m: 1}, {mode: ArborTree, k: 128, m: 1}} {
		if _, _, e := p.GatePrime(true); e != ErrShape {
			t.Fatal("shape")
		}
	}
}

func TestGateCenteredRecipe(t *testing.T) {
	var r arbor.Recipe
	r[0] = 2
	r[2] = 0x03
	r[18], r[19], r[20], r[21] = 2, 3, 4, 5
	for width := 0; width <= 12; width++ {
		const m = 257
		a := make([]int8, 128*m)
		var q, b, total int
		for i := range m {
			w := (width + i%2) % 13
			for j := range w {
				a[128*i+j] = 1
			}
			t := w
			if w < 2 {
				t = 2 - w
			} else {
				t -= 2
			}
			if w >= 4 {
				t--
			}
			if w >= 6 {
				t--
			}
			q += t / 4
			b += t % 4
			total += t
		}
		p, e := PackArbor(a, m, 128, ArborCenter, &r)
		if e != nil || p.Bytes() != 21+m+total {
			t.Fatal(width, e)
		}
		for i, want := range [...]bool{total >= 4*m, 4*q > 2*b+m} {
			_, got, e := p.GatePrime(i == 1)
			if e != nil || got != want {
				t.Fatal(width, i, want, e)
			}
		}
	}
}
