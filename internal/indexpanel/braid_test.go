package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestBraid(t *testing.T) {
	rng := rand.New(rand.NewPCG(128, 32))
	for _, m := range []int{1, 2, 127, 251} {
		for off := range 4 {
			a, b := make([]int8, 128*m+off)[off:], make([]int8, 512+off)[off:]
			for i := range a {
				switch i / 128 {
				case 0:
					a[i] = 1
				case 1:
					a[i] = 0
				default:
					if i/128 < 130 {
						if i/128-2 == i%128 {
							a[i] = 1
						}
					} else {
						a[i] = int8(rng.IntN(2))
					}
				}
			}
			for i := range b {
				b[i] = [...]int8{-128, 127, int8(i), int8(rng.Uint32())}[i%4]
			}
			want := reference(a, b, m, 128)
			x, y := slices.Clone(a), slices.Clone(b)
			for mode := BraidFold32; mode <= BraidPipe74; mode++ {
				p, e := BindBraid(a, m, 128, mode)
				if e != nil || p.Bytes() != 128*m || 4*p.WorkLen4() != [...]int{512, 512, 512, 4096, 4096, 8192, 9216, 14336, 16896}[mode] {
					t.Fatal("layout", mode)
				}
				check(t, p, b, want)
				if !slices.Equal(x, a) || !slices.Equal(y, b) {
					t.Fatal("input mutation")
				}
			}
		}
	}
}

func TestBraidInvalid(t *testing.T) {
	a, b, d, w := make([]int8, 128), make([]int8, 512), make([]int32, 4), make([]uint32, 4224)
	for _, x := range [][3]int{{1, 0, 0}, {0, 128, 0}, {1, 127, 1}, {1, 128, 9}, {2, 128, 0}, {-1, 1, 0}} {
		if _, e := BindBraid(a, x[0], x[1], BraidMode(x[2])); e == nil {
			t.Fatal(x)
		}
	}
	for i := range a {
		a[i] = 1
	}
	for mode := BraidFold32; mode <= BraidPipe74; mode++ {
		p, e := BindBraid(a, 1, 128, mode)
		if e != nil {
			t.Fatal(e)
		}
		for i := range a {
			for bit := 1; bit <= 7; bit++ {
				a[i] = int8(1<<bit) | 1
				if p.Mul4(d, b, w) == nil {
					t.Fatal(mode, i, bit)
				}
			}
			a[i] = 1
		}
	}
}
