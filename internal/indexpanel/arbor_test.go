package indexpanel

import (
	"math/rand/v2"
	"testing"

	"fmatrix/internal/arbor"
)

func TestArbor(t *testing.T) {
	rng := rand.New(rand.NewPCG(32, 64))
	for _, k := range []int{1, 2, 3, 7, 8, 9, 15, 31, 64, 65, 96, 127, 128} {
		for _, m := range []int{1, 31, 32, 33, 65, 127, 257} {
			a, b := make([]int8, m*k), make([]int8, k*4)
			for i := range a {
				a[i] = int8(rng.IntN(2))
			}
			for j := range k {
				a[j] = 1
			}
			if m > 1 {
				clear(a[k : 2*k])
			}
			for i := range b {
				b[i] = [...]int8{-128, 127, int8(i), int8(rng.Uint32())}[i%4]
			}
			r, e := arbor.Design(a, m, k)
			if e != nil {
				t.Fatal(e)
			}
			for trial := range 2 {
				// Reapplying a frozen recipe must work on any other left,
				// even when orientation or the common pairs change.
				if trial == 1 {
					for i := range a {
						a[i] ^= 1
					}
				}
				want := reference(a, b, m, k)
				for mode := ArborTree; mode <= ArborLengths; mode++ {
					recipe := r[min(int(mode), arbor.Hybrid)]
					p, e := PackArbor(a, m, k, mode, &recipe)
					if e != nil {
						t.Fatal(k, m, mode, e)
					}
					clear(recipe[:])
					check(t, p, b, want)
				}
			}
		}
	}
}

func TestArborLengths(t *testing.T) {
	var r arbor.Recipe
	for n := 255; n <= 257; n++ {
		rows := make([]byte, 0)
		want := make([]int32, 0)
		for i := range n {
			x, y := i%16, i/16
			rows = append(rows, byte(x), byte(y))
			for j := range x + y {
				rows = append(rows, byte(j))
			}
			for range 4 {
				want = append(want, int32(x-y))
			}
		}
		b := make([]int8, 512)
		for i := range b {
			b[i] = 1
		}
		p := Arbor{ArborLengths, n, 128, arborData(&r, rows, n, 128, ArborLengths)}
		if (p.data[0]&128 != 0) != (n > 256) {
			t.Fatal("header limit", n)
		}
		check(t, &p, b, want)
	}
	for x := 0; x <= 128; x++ {
		for y := 0; y <= 128-x; y++ {
			a, b, n := narrowFirst(byte(x), byte(y))
			switch {
			case n == 1:
				if int(a&15) != x || int(a>>4) != y {
					t.Fatal(x, y)
				}
			case b == 255:
				if a != 128 || x != 128 || y != 0 {
					t.Fatal(x, y)
				}
			case int(a&127) != x || int(b) != y:
				t.Fatal(x, y)
			}
		}
	}
	if _, e := PackArbor([]int8{0}, 1, 1, 0, nil); e == nil {
		t.Fatal("nil recipe")
	}
	if _, e := PackArbor([]int8{2}, 1, 1, 0, &r); e == nil {
		t.Fatal("binary")
	}
	r[0] = 1
	if _, e := PackArbor([]int8{1, 0}, 1, 2, ArborHybrid, &r); e == nil {
		t.Fatal("duplicate")
	}
}
