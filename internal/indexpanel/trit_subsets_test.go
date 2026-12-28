//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"testing"
)

func TestTritSubsets(t *testing.T) {
	r := rand.New(rand.NewPCG(937, 506))
	for _, m := range []int{1, 2, 3, 31, 257, 1021, 4096} {
		a := make([]int8, 128*m)
		for i := range a {
			v := int8(r.IntN(3)) - 1
			if i < 128 {
				v = 1
			} else if i < 256 {
				v = -1
			} else if i < 384 {
				v = 0
			}
			a[i] = v
		}
		p, e := PackTritMasks(a, m, 128)
		if e != nil || p.Bytes() != 32*m || p.BackingBytes() != 32*m || p.WorkLen4() != 1024 {
			t.Fatal(m, e)
		}
		for i, z := range p.data {
			if z&(z>>4) != 0 {
				t.Fatal(i, "overlap")
			}
			for j := range 4 {
				if int8((z>>j)&1)-int8((z>>(4+j))&1) != a[4*i+j] {
					t.Fatal(i, j, "mask")
				}
			}
		}
		w := make([]uint32, 1025)
		for i := range w {
			w[i] = ^uint32(0)
		}
		b := make([]int8, 513)
		d := make([]int32, 4*m+1)
		d[len(d)-1] = 7
		for rep := range 3 {
			for i := range b {
				b[i] = int8(r.Uint32())
				if rep == 0 {
					b[i] = -128
				}
				if rep == 1 {
					b[i] = 127
				}
			}
			start := rep & 1
			if e := p.Mul4(d[:4*m], b[start:start+512], w); e != nil {
				t.Fatal(e)
			}
			if d[len(d)-1] != 7 || w[1024] != ^uint32(0) {
				t.Fatal("overrun")
			}
			for i, v := range d[:4*m] {
				var s int32
				for j := range 128 {
					s += int32(a[128*(i/4)+j]) * int32(b[start+4*j+(i%4)])
				}
				if v != s {
					t.Fatal(m, rep, i, s, v)
				}
			}
		}
		if m == 31 {
			if n := testing.AllocsPerRun(10, func() {
				if p.Mul4(d[:4*m], b[:512], w) != nil {
					panic("product")
				}
			}); n != 0 {
				t.Fatal(n)
			}
		}
	}
}

func TestTritSubsetsReject(t *testing.T) {
	a := make([]int8, 128)
	p, _ := PackTritMasks(a, 1, 128)
	d, b, w := make([]int32, 4), make([]int8, 512), make([]uint32, 1024)
	d[0], w[0] = 123, 456
	if p.Mul4(d[:3], b, w) != ErrShape || p.Mul4(d, b[:511], w) != ErrShape || p.Mul4(d, b, w[:1023]) != ErrShape ||
		(*TritMasks)(nil).Mul4(d, b, w) != ErrShape || d[0] != 123 || w[0] != 456 {
		t.Fatal("rejected buffers touched")
	}
	for i := range 128 {
		a[i] = 2
		if _, e := PackTritMasks(a, 1, 128); e != ErrShape {
			t.Fatal(i, "invalid left")
		}
		a[i] = 0
	}
	for _, mk := range [][2]int{{0, 128}, {1, 127}, {1, 129}, {4097, 128}, {2, 128}} {
		if _, e := PackTritMasks(a, mk[0], mk[1]); e != ErrShape {
			t.Fatal(mk)
		}
	}
}

func TestTritSubsetsHalf(t *testing.T) {
	r := rand.New(rand.NewPCG(1296, 722))
	for _, m := range []int{1, 2, 3, 15, 16, 17, 256, 4093, 4096} {
		a, b := make([]int8, m*128), make([]int8, 512)
		for i := range a {
			a[i] = int8(r.IntN(3)) - 1
		}
		for i := range b {
			b[i] = int8(r.Uint32())
		}
		q, err := PackTritMasks2(a, m, 128)
		p, _ := PackTritMasks(a, m, 128)
		if err != nil || q.WorkLen4() != 512 || q.Bytes() != 32*m {
			t.Fatal(m, err)
		}
		ref := make([]int32, 4*m)
		if err := p.Mul4(ref, b, make([]uint32, 1024)); err != nil {
			t.Fatal(err)
		}
		w := make([]uint32, 513)
		w[512] = 42
		dst := make([]int32, 4*m+2)
		if q.Mul4(ref, b, w[:511]) != ErrShape {
			t.Fatal("workspace")
		}
		for start := range 2 {
			clear(dst)
			y := dst[start : start+4*m]
			if err := q.Mul4(y, b, w); err != nil {
				t.Fatal(err)
			}
			if dst[4*m+start] != 0 || start == 1 && dst[0] != 0 || w[512] != 42 {
				t.Fatal("overrun")
			}
			for i, x := range y {
				if x != ref[i] {
					t.Fatal(m, i, x, ref[i])
				}
			}
			if m == 16 && testing.AllocsPerRun(10, func() { _ = q.Mul4(y, b, w) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
}
