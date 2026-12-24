package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/colpair"
)

type packed4 interface {
	Right4([]int8, []uint32) error
	Mul4([]int32, []uint32) error
	WorkLen4() int
}

type raw4 interface {
	Mul4([]int32, []int8) error
}

func oracle4(a, b []int8, m, k int) []int32 {
	y := make([]int32, 4*m)
	for i := range m {
		for j, v := range a[i*k : (i+1)*k] {
			for t := range 4 {
				y[4*i+t] += int32(v) * int32(b[4*j+t])
			}
		}
	}
	return y
}

func TestPanel(t *testing.T) {
	const m = 5
	rng := rand.New(rand.NewPCG(995, 8))
	for _, k := range []int{1, 2, 3, 4, 5, 7, 8, 13, 31, 63, 64, 65, 127, 256, 783, 784, 787, 16383, 16384, 16385, 32769, 65535, 65536, 65537, 131071} {
		a := make([]int8, k*m)
		for j := range k {
			a[k+j] = -128
			a[2*k+j] = int8(rng.Uint32())
			if rng.IntN(7) == 0 {
				a[3*k+j] = int8(rng.Uint32())
			}
		}
		a[len(a)-1] = -128
		for j := 16383; j < k; j += 16384 {
			a[4*k+j] = 127
		}
		csr, e := PackCSR(a, m, k)
		direct, f := PackDirect(a, m, k)
		near, g := PackNear(a, m, k, 1)
		near3, h := PackNear(a, m, k, 3)
		shared, i := PackShared(a, m, k, colpair.SmallFirst)
		dense, j := BindBytes(a, m, k)
		if e != nil || f != nil || g != nil || h != nil || i != nil || j != nil || direct.Bytes() != near.Bytes() || direct.Records() != near.Records() {
			t.Fatal(k, e, f, g, h, i, j)
		}
		for trial := range 3 {
			b := make([]int8, k*4+trial)[trial:]
			for pos := range b {
				b[pos] = int8(rng.Uint32())
				if trial == 0 && pos%4 == 0 {
					b[pos] = -128
				}
			}
			want := oracle4(a, b, m, k)
			dst := make([]int32, len(want)+2)
			dst[0], dst[len(dst)-1] = 9, 11
			out := dst[1 : len(dst)-1]
			for _, method := range []packed4{dense, near, near3, shared} {
				buf := make([]uint32, method.WorkLen4()+2)
				for x := range buf {
					buf[x] = 0xcafefeed
				}
				work := buf[1 : len(buf)-1]
				clear(out)
				if method.Right4(b, work) != nil || method.Mul4(out, work) != nil || !slices.Equal(out, want) ||
					buf[0] != 0xcafefeed || buf[len(buf)-1] != 0xcafefeed || dst[0] != 9 || dst[len(dst)-1] != 11 {
					t.Fatalf("k=%d trial=%d %T output %v want %v", k, trial, method, out, want)
				}
				if method.Right4(b[1:], work) != ErrShape || method.Mul4(out[1:], work) != ErrShape ||
					method.Right4(b, work[1:]) != ErrShape || method.Mul4(out, work[1:]) != ErrShape {
					t.Fatal("packed shape", k)
				}
				if k == 784 && testing.AllocsPerRun(5, func() { method.Right4(b, work); method.Mul4(out, work) }) != 0 {
					t.Fatal("packed allocation")
				}
			}
			for _, method := range []raw4{csr, direct} {
				clear(out)
				if method.Mul4(out, b) != nil || !slices.Equal(out, want) || dst[0] != 9 || dst[len(dst)-1] != 11 {
					t.Fatalf("k=%d trial=%d %T got %v want %v", k, trial, method, out, want)
				}
				if method.Mul4(out[1:], b) != ErrShape || method.Mul4(out, b[1:]) != ErrShape {
					t.Fatal("raw shape", k)
				}
				if k == 784 && testing.AllocsPerRun(5, func() { method.Mul4(out, b) }) != 0 {
					t.Fatal("raw allocation")
				}
			}
		}
	}
}

func TestZeroPanel(t *testing.T) {
	const m, k = 3, 17
	a, b := make([]int8, m*k), make([]int8, 4*k)
	near, _ := PackNear(a, m, k, 2)
	shared, _ := PackShared(a, m, k, colpair.Refine)
	raw, _ := PackDirect(a, m, k)
	csr, _ := PackCSR(a, m, k)
	dst := make([]int32, 4*m)
	want := slices.Clone(dst)
	for _, p := range []packed4{near, shared} {
		dst[1] = 42
		if p.WorkLen4() != 0 || p.Right4(b, nil) != nil || p.Mul4(dst, nil) != nil || !slices.Equal(dst, want) {
			t.Fatal("empty packed")
		}
	}
	for _, p := range []raw4{raw, csr} {
		dst[1] = 42
		if p.Mul4(dst, b) != nil || !slices.Equal(dst, want) {
			t.Fatal("empty sparse")
		}
	}
	signed, _ := PackSigned(a, m, k, 0)
	if signed.Right4(b, nil) != ErrShape || signed.Mul4(dst, nil) != ErrShape {
		t.Fatal("signed layout")
	}
	if _, err := PackDirect(a, 1, 2); err != ErrShape {
		t.Fatal("shape")
	}
}
