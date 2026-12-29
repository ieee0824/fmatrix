package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func TestSignChain48Wrap(t *testing.T) {
	// All 48 positive signs select all bits in each Gray word.
	// With B=-128 this makes two uncorrected sweeps total -38912.
	// Force a positive overflow and opposite signs side by side.
	a := make([]int8, 128)
	for i := range a {
		a[i] = 1
	}
	b := make([]int8, 512)
	for j := range 128 {
		b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = -128, 127, -127, 126
	}
	w := make([]uint32, 1010)
	var fix, sum uint64
	for pass := range 2 {
		var starts [8]int
		fix, starts = chain48Tables(w, b, pass, fix)
		for j, start := range starts {
			for rank := range 64 {
				x := rank ^ (rank >> 1)
				for k := range 4 {
					want := int16(2*j) * int16(b[k])
					for r := range 6 {
						if (x>>r)&1 != 0 {
							want += 2 * int16(b[k])
						}
					}
					if int16(roundEntry(w, start+rank)>>(16*k)) != want {
						t.Fatal(pass, j, rank, k, want)
					}
				}
			}
			sum = roundAdd(sum, roundEntry(w, start+42), false)
		}
	}
	if int16(sum) != 26624 || int16(sum>>16) != -26928 {
		t.Fatal("did not exercise wrap", sum)
	}
	p, e := PackSignChain48(a, 1, 128)
	dst := make([]int32, 4)
	if e != nil || p.Mul4(dst, b, w) != nil || !slices.Equal(dst, reference(a, b, 1, 128)) {
		t.Fatal("correction", dst)
	}
}

func TestSignChain48Product(t *testing.T) {
	g := rand.New(rand.NewPCG(20261229, 58))
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 31, 32, 45, 63, 96, 149, 257, 512, 1024, 4096} {
		a, b := make([]int8, m*128), make([]int8, 512)
		for i := range a {
			a[i] = int8(g.Uint32()&1)*2 - 1
		}
		for i := range b {
			b[i] = int8(g.Uint32())
		}
		p, e := PackSignChain48(a, m, 128)
		ref, f := PackSignShift48Go(a, m, 128)
		if e != nil || f != nil || p.Bytes() != 16*m || p.WorkLen4() != 1010 || !slices.Equal(ref.data, p.data) {
			t.Fatal(m, e, f)
		}
		want := reference(a, b, m, 128)
		for _, align := range []uintptr{0, 4} {
			dst, w := make([]int32, 4*m+2), make([]uint32, 1013)
			start := 1
			if uintptr(unsafe.Pointer(&w[start]))&7 != align {
				start++
			}
			end := start + p.WorkLen4()
			dst[0], dst[len(dst)-1] = -91, -93
			w[start-1], w[end] = 941, 942
			e := p.Mul4(dst[1:len(dst)-1], b, w[start:end])
			if e != nil || !slices.Equal(want, dst[1:len(dst)-1]) || !slices.Equal(p.data, ref.data) ||
				dst[0] != -91 || dst[len(dst)-1] != -93 || w[start-1] != 941 || w[end] != 942 {
				t.Fatal(m, align, e)
			}
			if p.Mul4(dst[1:len(dst)-1], b, w[start:end-1]) != ErrShape {
				t.Fatal("work")
			}
		}
	}
}
