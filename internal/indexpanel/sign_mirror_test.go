package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMirrorRanks(t *testing.T) {
	for j := range 4 {
		for b := range 256 {
			for _, z := range []uint32{0, 0xffffffff, 0x5581ff31} {
				in := z&^(255<<uint(8*j)) | uint32(b)<<uint(8*j)
				coded := mirrorRanks(in)
				for k := range 4 {
					c := byte(coded >> uint(8*k))
					l := c & 127
					v := l ^ (l >> 1)
					if c&128 != 0 {
						v = ^v
					}
					if v != byte(in>>uint(8*k)) {
						t.Fatalf("%x %x %d", in, coded, k)
					}
				}
			}
		}
	}
}

func TestMirrorProducts(t *testing.T) {
	g := rand.New(rand.NewPCG(20261229, 47))
	for _, m := range []int{1, 2, 3, 4, 5, 7, 8, 9, 128, 257, 511, 512, 513, 514, 515, 641, 1024, 4096} {
		a, b := make([]int8, 128*m), make([]int8, 512)
		for i := range a {
			u, j := i/128, (i%128)/8
			x := u
			if u > 255 {
				x = g.IntN(256)
			} else {
				x += j * 71
			}
			if u < 2 {
				x = u * 255
			}
			a[i] = int8(2*(x>>(i%8)&1) - 1)
		}
		for i := range b {
			b[i] = int8(g.Uint32())
			if i%4 == 0 {
				b[i] = -128
			}
			if i%4 == 1 {
				b[i] = 127
			}
		}
		p, err := PackSignMirror(a, m, 128)
		if err != nil || p.Bytes() != 16*m || p.WorkLen4() != 1024 {
			t.Fatal(m, err)
		}
		want := reference(a, b, m, 128)
		check(t, p, b, want)
		keep, bc := slices.Clone(p.data), slices.Clone(b)
		for off := range 2 {
			dst, w := make([]int32, 4*m+3), make([]uint32, 1027)
			dst[off], dst[off+1+4*m] = 42, -77
			w[off], w[off+1025] = 61, 87
			out, work := dst[off+1:][:4*m], w[off+1:][:1024]
			if testing.AllocsPerRun(3, func() {
				if p.Mul4(out, b, work) != nil {
					panic("mul4")
				}
			}) != 0 {
				t.Fatal("allocation", m)
			}
			if !slices.Equal(out, want) || !slices.Equal(bc, b) || !slices.Equal(keep, p.data) ||
				dst[off] != 42 || dst[off+1+4*m] != -77 || w[off] != 61 || w[off+1025] != 87 {
				t.Fatal(m, off)
			}
		}
	}
}

func TestMirrorErrors(t *testing.T) {
	a := make([]int8, 128)
	for i := range a {
		a[i] = 1
	}
	for i := range 128 {
		for _, bad := range []int8{-128, -2, 0, 2, 127} {
			a[i] = bad
			if p, e := PackSignMirror(a, 1, 128); e != ErrShape || p != nil {
				t.Fatal(i, bad)
			}
		}
		a[i] = 1
	}
	for _, dims := range [][2]int{{0, 128}, {4097, 128}, {2, 64}, {2, 128}} {
		if _, e := PackSignMirror(a, dims[0], dims[1]); e != ErrShape {
			t.Fatal(dims)
		}
	}
	p, e := PackSignMirror(a, 1, 128)
	d, b, w := make([]int32, 4), make([]int8, 512), make([]uint32, 1024)
	if e != nil || (*SignMirror)(nil).Mul4(d, b, w) != ErrShape || p.Mul4(d[:3], b, w) != ErrShape || p.Mul4(d, b[:511], w) != ErrShape || p.Mul4(d, b, w[:1023]) != ErrShape {
		t.Fatal("shape")
	}
}
