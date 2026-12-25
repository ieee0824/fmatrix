package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCover4Layouts(t *testing.T) {
	const m = 8
	rng := rand.New(rand.NewPCG(3607, 187))
	for _, k := range []int{1, 2, 3, 4, 5, 7, 13, 15, 16, 17, 63, 96, 511, 8191, 8192, 8193, 16401, 131071} {
		a := make([]int8, m*k+3)[3:]
		b := make([]int8, k*4+1)[1:]
		for j := range k {
			a[j] = -128
			if j%32 < 16 {
				a[k+j] = 127
			}
			if j%8192 == 8191 || j == k-1 {
				a[2*k+j] = 33
			}
			if j%8192 == 19 || j%8192 == 8117 {
				a[3*k+j] = -128
			}
			if j%127 < 9 {
				a[4*k+j] = int8(j * 83)
			}
			if rng.IntN(43) < 2 {
				a[5*k+j] = int8(rng.Uint32())
			}
			if rng.IntN(3) == 0 {
				a[6*k+j] = int8(rng.Uint32())
			}
			for c := range 4 {
				b[4*j+c] = int8(rng.Uint32())
			}
			b[4*j] = -128
		}
		p, err := PackCover4(a, m, k)
		if err != nil || p.MixedSegments() != 0 || len(p.sparse) != 0 ||
			p.Bytes() != 4*(len(p.desc)+p.ExtraRanges())+2*p.DensePairs() {
			t.Fatal("cover storage", k, err)
		}
		compact, err := PackChain4(a, m, k, false, true)
		if err != nil || compact.Bytes() > p.Bytes() || compact.WorkLen4() != p.WorkLen4() {
			t.Fatal("minimum", k)
		}
		dst := make([]int32, 4*m+2)
		work := make([]uint32, p.WorkLen4()+2)
		dst[0], dst[4*m+1] = 19, -38
		work[0], work[len(work)-1] = 673, 521
		y, w := dst[1:4*m+1], work[1:len(work)-1]
		want := oracle4(a, b, m, k)
		clear(a)
		if p.MulCover4(y, b, w) != nil || !slices.Equal(y, want) {
			t.Fatal("specialized", k, y, want)
		}
		clear(y)
		if p.Right4(b, w) != nil || p.Mul4(y, w) != nil || !slices.Equal(y, want) {
			t.Fatal("generic", k, y, want)
		}
		if dst[0] != 19 || dst[4*m+1] != -38 || work[0] != 673 || work[len(work)-1] != 521 {
			t.Fatal("sentinel", k)
		}
		if p.MulCover4(y, b[1:], w) != ErrShape || p.MulCover4(y, b, w[1:]) != ErrShape ||
			p.MulCover4(y[1:], b, w) != ErrShape {
			t.Fatal("shape", k)
		}
	}
	if _, err := PackCover4(nil, 1, 2); err != ErrShape {
		t.Fatal("invalid source")
	}
}
