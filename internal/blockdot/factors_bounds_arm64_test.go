//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"golang.org/x/sys/cpu"
	"math/rand/v2"
	"slices"
	"testing"
)

func guardFactors(t *testing.T, a []int8, m, k int) {
	t.Helper()
	b := zipBounded(t, make([]int8, k*4))
	for i := range b {
		b[i] = int8(93*i + 128)
	}
	expected := oracle4(a, b, m, k)
	for _, mode := range []int{Words8, RightPaired8} {
		q, err := PackFactors4(a, m, k, mode)
		if err != nil {
			t.Fatal(m, k, mode, err)
		}
		q.ids = zipBounded(t, q.ids)
		q.ends = zipBounded(t, q.ends)
		q.parts.p.desc = zipBounded(t, q.parts.p.desc)
		q.parts.p.sparse = zipBounded(t, q.parts.p.sparse)
		w := zipBounded(t, make([]uint32, q.WorkLen4()))
		dst := zipBounded(t, make([]int32, m*4))
		for i, v := range expected {
			dst[i] = ^v
		}
		for i := range w {
			w[i] = 0xffffffff
		}
		if err := q.Mul4(dst, b, w); err != nil || !slices.Equal(dst, expected) {
			t.Fatal(m, k, mode, err, dst, expected)
		}
		for i, v := range expected {
			dst[i] = ^v
		}
		if err := q.MulFast4(dst, b, w); err != nil || !slices.Equal(dst, expected) {
			t.Fatal("vector gather", m, k, mode, err, dst, expected)
		}
		if len(w) > 0 && q.Mul4(dst, b, w[1:]) != ErrShape || q.Mul4(dst, b[1:], w) != ErrShape ||
			q.Mul4(dst[1:], b, w) != ErrShape {
			t.Fatal("shape not rejected")
		}
		guardScan(t, q, b, dst, w, expected)
		if testing.AllocsPerRun(4, func() { _ = q.Mul4(dst, b, w) }) != 0 {
			t.Fatal("product allocation")
		}
	}
}

func TestFactorsReadBounds(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	guardFactors(t, crossedSupport(false), 64, 512)
	guardFactors(t, crossedSupport(true), 64, 512)
	guardFactors(t, make([]int8, 12), 3, 4)
	rng := rand.New(rand.NewPCG(872, 194))
	for _, k := range []int{4, 12, 16, 824, 8188, 8192, 8196, 16388, 24576, 131068} {
		const m = 6
		a := make([]int8, m*k)
		for j := range k {
			mask := rng.IntN(1 << (m - 1))
			if j%31 < 8 && j > 12 {
				continue
			}
			w := int8(rng.Uint32()) | 1
			for i := range m {
				if mask>>i&1 != 0 {
					a[i*k+j] = w
				} else if i == 0 && j%13 == 0 {
					a[j] = -128
				}
			}
		}
		// At least one class has only a last-segment record.
		a[m*k-1] = 127
		guardFactors(t, a, m, k)
	}
}
