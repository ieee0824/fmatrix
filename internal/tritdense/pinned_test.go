package tritdense

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPinned(t *testing.T) {
	r := rand.New(rand.NewPCG(174, 5))
	for m := 1; m <= 4097; m++ {
		if m > 33 && m < 4095 && m != 127 && m != 509 {
			continue
		}
		a := inputs(m*128, r)
		p, err := Pack(a, m, 128)
		if err != nil {
			t.Fatal(err)
		}
		buf := make([]int32, m+2)
		const guard = 123456789
		buf[0], buf[m+1] = guard, guard
		for range 3 {
			b := inputs(128, r)
			if err := p.MulPinned(buf[1:m+1], b); err != nil {
				t.Fatal(m, err)
			}
			want := direct(a, b, m, 128, 1)
			if !slices.Equal(want, buf[1:m+1]) || buf[0] != guard || buf[m+1] != guard {
				t.Fatal("pinned", m)
			}
			if m == 17 {
				if n := testing.AllocsPerRun(10, func() {
					if err := p.MulPinned(buf[1:m+1], b); err != nil {
						t.Fatal(err)
					}
				}); n != 0 {
					t.Fatal("allocations", n)
				}
			}
		}
	}
}

func TestPinnedReject(t *testing.T) {
	dst := []int32{22, 11}
	x := make([]int8, 128)
	p, _ := Pack(x, 1, 128)
	wrong, _ := Pack(x, 2, 64)
	for _, err := range []error{
		p.MulPinned(dst, x), p.MulPinned(dst[:1], x[:127]), wrong.MulPinned(dst, x), (*Plan)(nil).MulPinned(dst, x),
	} {
		if err != ErrShape || dst[0] != 22 || dst[1] != 11 {
			t.Fatal(err, dst)
		}
	}
}
