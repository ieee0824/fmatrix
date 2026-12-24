package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func TestSignedDomain(t *testing.T) {
	x := make([]int8, 128)
	for pos := range 128 {
		for v := -128; v <= 127; v++ {
			x[pos] = int8(v)
			_, err := PackSigned(x, 1, len(x), 0)
			if (err == nil) != (v >= -8 && v < 8) {
				t.Fatal(v, pos, err)
			}
			x[pos] = 0
		}
	}
}

func TestUniform(t *testing.T) {
	r := rand.New(rand.NewPCG(493773, 50213))
	for _, k := range []int{1, 4, 5, 7, 8, 15, 16, 17, 63, 64, 65, 129, 511, 512, 784, 8192, 131071} {
		const m = 5
		for misalign := range 2 {
			x := make([]int8, k+misalign)[misalign:]
			src := make([]int8, m*k+misalign)[misalign:]
			for i := range x {
				x[i] = int8(r.Uint32())
				if k > 8192 {
					x[i] = -128
				}
			}
			for _, raw := range []bool{false, true} {
				want := make([]int32, m)
				for i := range src {
					if raw {
						src[i] = int8(r.Uint32())
					} else {
						src[i] = int8(r.IntN(16) - 8)
					}
					if k > 8192 {
						src[i] = -8
						if raw {
							src[i] = -128
						}
					}
					want[i/k] += int32(x[i%k]) * int32(src[i])
				}
				var u *Uniform
				var err error
				if raw {
					u, err = BindBytes(src, m, k)
					alias := k%64 == 0 && uintptr(unsafe.Pointer(&src[0]))%4 == 0
					if err != nil || (&src[0] == &u.raw[0]) != alias || u.Bytes() != 64*m*((k+63)/64) {
						t.Fatal("alignment", k, err)
					}
				} else {
					off := 4 * r.IntN(8)
					u, err = PackSigned(src, m, k, off)
					if err != nil || u.Offset() != off || u.Bytes() != 32*m*((k+63)/64)+60 {
						t.Fatal("signed", k, err)
					}
					clear(src)
				}
				work := make([]uint32, u.WorkLen()+1)
				for i := range work {
					work[i] = 0xcccccccc
				}
				dst := make([]int32, m+1)
				dst[m] = 23
				if u.Right(x, work) != nil || u.Mul(dst[:m], work) != nil ||
					!slices.Equal(want, dst[:m]) || work[u.WorkLen()] != 0xcccccccc || dst[m] != 23 {
					t.Fatal(k, raw, misalign, dst, want)
				}
				if u.Right(x, work[2:]) != ErrShape || u.Right(x[1:], work) != ErrShape ||
					u.Mul(dst, work) != ErrShape || u.Mul(dst[:m], work[2:]) != ErrShape {
					t.Fatal("buffers")
				}
				if k == 784 && testing.AllocsPerRun(20, func() {
					u.Right(x, work)
					u.Mul(dst[:m], work)
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
}
