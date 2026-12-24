package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestOffset4(t *testing.T) {
	const m = 5
	rnd := rand.New(rand.NewPCG(43, 641))
	widths := []int{1, 2, 3, 7, 8, 15, 16, 17, 32, 96, 127, 131071}
	for _, n := range []int{2048, 4096, 8192, 16384, 32768, 65536} {
		widths = append(widths, n-1, n, n+1)
	}
	for _, k := range widths {
		a := make([]int8, k*m)
		for j := range k {
			a[k+j] = -128
			if j%11 == 0 || j%2048 == 0 || j%2048 == 2047 {
				a[k*2+j] = int8(rnd.Uint32()) | 1
			}
			a[k*3+j] = int8(rnd.Uint32())
		}
		a[len(a)-1] = 127
		dense, err := BindDense4(a, m, k)
		if err != nil || dense.Bytes() != m*((k+15)&^15) {
			t.Fatal(k, err)
		}
		all := []packed4{dense}
		for kind := OffsetCSR; kind <= OffsetShared; kind++ {
			p, err := PackOffset4(a, m, k, kind)
			if err != nil || len(p.ends) != m*((p.work+segmentWords-1)/segmentWords) {
				t.Fatal(k, kind, err)
			}
			bound := uint32(8)
			if kind != OffsetCSR {
				bound = 16
			}
			for _, w := range p.items {
				if (w>>16)%bound != 0 {
					t.Fatal("unaligned")
				}
			}
			all = append(all, p)
		}
		for i := range 3 {
			b := make([]int8, k*4+i)[i:]
			for j := range b {
				b[j] = int8(rnd.Uint32())
				if i == 0 && j%4 == 1 {
					b[j] = -128
				}
			}
			want := oracle4(a, b, m, k)
			for idx, p := range all {
				buf := make([]uint32, p.WorkLen4()+1)
				dst := make([]int32, 4*m+1)
				for j := range buf {
					buf[j] = 0x54325432
				}
				dst[4*m] = 89
				if p.Right4(b, buf) != nil || p.Mul4(dst[:4*m], buf) != nil || !slices.Equal(dst[:4*m], want) ||
					dst[4*m] != 89 || buf[p.WorkLen4()] != 0x54325432 {
					t.Fatal(k, idx, i, dst, want)
				}
				if p.Right4(b[1:], buf) != ErrShape || p.Right4(b, buf[2:]) != ErrShape ||
					p.Mul4(dst, buf) != ErrShape || p.Mul4(dst[:4*m], buf[2:]) != ErrShape {
					t.Fatal("shape")
				}
				if k == 96 && testing.AllocsPerRun(3, func() { p.Right4(b, buf); p.Mul4(dst[:4*m], buf) }) != 0 {
					t.Fatal("heap")
				}
			}
		}
	}
}

func TestEmptyOffset4(t *testing.T) {
	a := make([]int8, 31)
	b := make([]int8, 124)
	dst := make([]int32, 4)
	for kind := OffsetCSR; kind <= OffsetShared; kind++ {
		p, err := PackOffset4(a, 1, len(a), kind)
		dst[1] = 33
		if err != nil || p.WorkLen4() != 0 || p.Right4(b, nil) != nil || p.Mul4(dst, nil) != nil || dst[1] != 0 {
			t.Fatal(kind, err)
		}
	}
	if _, err := PackOffset4(a, 1, len(a), 255); err != ErrShape {
		t.Fatal("kind")
	}
	if _, err := BindDense4(a, 1, 0); err != ErrShape {
		t.Fatal("width")
	}
}
