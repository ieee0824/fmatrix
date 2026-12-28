package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestOpening(t *testing.T) {
	rng := rand.New(rand.NewPCG(403, 16))
	for _, m := range []int{1, 2, 17, 257} {
		for off := range 4 {
			a, b := make([]int8, 128*m+off)[off:], make([]int8, 512+off)[off:]
			for i := range a {
				z := i / 128
				switch z {
				case 0:
					a[i] = 1
				case 1:
					a[i] = 0
				default:
					a[i] = int8(rng.IntN(2))
				}
			}
			for i := range b {
				b[i] = [...]int8{-128, 127, int8(i), int8(rng.Uint32())}[i%4]
			}
			ref := reference(a, b, m, 128)
			old := slices.Clone(a)
			for mode := Stream4; mode <= StreamSparse; mode++ {
				p, e := BindOpening(a, m, 128, mode)
				if e != nil {
					t.Fatal(e)
				}
				if _, e := p.Retained(); e == nil {
					t.Fatal("saved before calculation")
				}
				check(t, p, b, ref)
				if !slices.Equal(a, old) {
					t.Fatal("mutated input")
				}
				// check also exercises rejection, which invalidates a saved view.
				if e := p.Mul4(make([]int32, 4*m), b, make([]uint32, p.WorkLen4())); e != nil {
					t.Fatal(e)
				}
				q, e := p.Retained()
				if mode != Keep4 {
					if e == nil || p.Bytes() != 128*m {
						t.Fatal("unexpected encoding")
					}
					continue
				}
				if e != nil || q.Bytes() != 16*m || p.Bytes() != 144*m {
					t.Fatal("retained length")
				}
				b2 := slices.Clone(b)
				slices.Reverse(b2)
				want := reference(a, b2, m, 128)
				clear(a)
				check(t, q, b2, want)
				copy(a, old)
			}
		}
	}
}

func TestOpeningReject(t *testing.T) {
	a, b, d, w := make([]int8, 128), make([]int8, 512), make([]int32, 4), make([]uint32, 8192)
	for _, v := range [][3]int{{0, 128, 0}, {1, 64, 0}, {-1, 128, 0}, {1, 128, 4}, {int(^uint(0) >> 1), 128, 0}} {
		if _, e := BindOpening(a, v[0], v[1], OpeningMode(v[2])); e == nil {
			t.Fatal(v)
		}
	}
	for mode := Stream4; mode <= StreamSparse; mode++ {
		p, e := BindOpening(a, 1, 128, mode)
		if e != nil || p.Mul4(d, b, w) != nil {
			t.Fatal("setup")
		}
		for i := range a {
			for j := 1; j <= 7; j++ {
				a[i] = int8(1<<j) | 1
				if p.Mul4(d, b, w) == nil {
					t.Fatalf("accepted %d at %d, mode %d", a[i], i, mode)
				}
				if _, e := p.Retained(); e == nil {
					t.Fatal("invalid saved result")
				}
			}
			a[i] = 0
		}
		if p.Mul4(d, b, w) != nil || p.Mul4(d[:3], b, w) == nil || p.Mul4(d, b[:511], w) == nil ||
			(p.WorkLen4() > 0 && p.Mul4(d, b, w[:p.WorkLen4()-1]) == nil) {
			t.Fatal("shape")
		}
		if _, e := p.Retained(); e == nil {
			t.Fatal("saved after shape failure")
		}
	}
}
