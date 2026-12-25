//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// Large common classes coexist with one private token per row and
// two-row classes whose positions are too sparse to merit sharing.
func partialMixedExample(k int) []int8 {
	const m = 64
	a := make([]int8, m*k)
	for i := range m {
		for off := 0; off < k; off += 8192 {
			for j := range 32 {
				a[i*k+off+4*j] = -128
				a[i*k+off+4*j+2] = 127
			}
		}
		a[i*k+141] = int8(i + 1)
		a[i*k+164+4*(i%32)] = 1
	}
	return a
}

func checkPartialProduct(t *testing.T, a []int8, m, k int) *PartialDict4 {
	t.Helper()
	q, err := PackPartialDict4(a, m, k)
	if err != nil {
		t.Fatal(m, k, err)
	}
	base, err := PackOctets4(a, m, k, RightPaired8)
	if err != nil || q.Bytes()+4*q.WorkLen4() > base.Bytes()+4*base.WorkLen4() {
		t.Fatal("retained cap", m, k, err)
	}
	if q.Classes() > partialLimit {
		t.Fatal("ID cap")
	}
	for _, p := range []*Octets4{q.local, q.dictionary} {
		if p != nil {
			p.p.desc = zipBounded(t, p.p.desc)
			p.p.outside = zipBounded(t, p.p.outside)
			p.p.sparse = zipBounded(t, p.p.sparse)
			p.p.dense = zipBounded(t, p.p.dense)
		}
	}
	q.events = zipBounded(t, q.events)
	q.counts = zipBounded(t, q.counts)
	w := zipBounded(t, make([]uint32, q.WorkLen4()))
	b := zipBounded(t, make([]int8, k*4))
	dst := zipBounded(t, make([]int32, m*4))
	checksum := q.Checksum()
	for v := range 2 {
		for i := range b {
			if v == 0 {
				b[i] = int8(193*i + 129)
			} else {
				b[i] = -128
			}
		}
		expected := oracle4(a, b, m, k)
		for i, x := range expected {
			dst[i] = ^x
		}
		for i := range w {
			w[i] = 0xfffefdfc
		}
		if err := q.Mul4(dst, b, w); err != nil || !slices.Equal(dst, expected) {
			t.Fatal("wrong answer", m, k, err, dst, expected)
		}
		if q.Checksum() != checksum {
			t.Fatal("mutated plan")
		}
	}
	if q.Mul4(dst[1:], b, w) != ErrShape || q.Mul4(dst, b[1:], w) != ErrShape ||
		len(w) > 0 && q.Mul4(dst, b, w[1:]) != ErrShape {
		t.Fatal("short slices")
	}
	if testing.AllocsPerRun(3, func() { _ = q.Mul4(dst, b, w) }) != 0 {
		t.Fatal("product allocation")
	}
	return q
}

func TestPartialProducts(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	if q := checkPartialProduct(t, crossedSupport(false), 64, 512); q.Mixed() || q.Classes() != 16 || q.References() != 79 || q.Records() != 128 {
		t.Fatal(q)
	}
	if q := checkPartialProduct(t, crossedSupport(true), 64, 512); q.Classes() != 0 || q.Bytes() != 3328 {
		t.Fatal(q)
	}
	for _, k := range []int{512, 8192, 24576} {
		if q := checkPartialProduct(t, partialMixedExample(k), 64, k); !q.Mixed() || q.Classes() != 1 || q.References() != 1 {
			t.Fatal("mixed", k, q.Classes(), q.References())
		}
	}
	zero := checkPartialProduct(t, make([]int8, 24), 6, 4)
	if zero.Classes() != 0 || zero.WorkLen4() != 0 {
		t.Fatal("zero")
	}
	for _, shape := range [][2]int{{0, 4}, {1, 3}, {6, 8}, {65537, 4}} {
		if q, e := PackPartialDict4(make([]int8, 24), shape[0], shape[1]); q != nil || e != ErrShape {
			t.Fatal(shape, q, e)
		}
	}
	// A one-row hole contains a different coefficient at the same slot.
	// The carry and the instantaneous correction can overflow before the
	// exact output is recovered. Each individual product fits in int32.
	const m = 12
	for _, k := range []int{256, 8196, 131068} {
		a := make([]int8, m*k)
		for i := range m {
			for j := range k {
				a[i*k+j] = -128
				if i%3 == 2 {
					a[i*k+j] = -127
				}
			}
		}
		q := checkPartialProduct(t, a, m, k)
		if q.Classes() != 2 {
			t.Fatal(k, q.Classes())
		}
		hole := false
		for _, x := range q.events {
			hole = hole || x&(partialTransient|partialMinus) == partialTransient|partialMinus
		}
		if !hole {
			t.Fatal("missing negative correction")
		}
	}
}

func TestPartialRandom(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no SDOT")
	}
	rng := rand.New(rand.NewPCG(539, 713))
	for range 128 {
		m, k := 1+rng.IntN(64), 4*(1+rng.IntN(128))
		a := make([]int8, m*k)
		classes := 1 + rng.IntN(16)
		sets := make([]uint64, classes)
		for g := range sets {
			sets[g] = rng.Uint64()
		}
		for j := 0; j < k; j += 4 {
			for d := range 2 {
				mask := sets[rng.IntN(classes)]
				x, y := int8(rng.Uint32()), int8(rng.Uint32())
				for i := range m {
					if mask>>i&1 != 0 {
						a[i*k+j+d] = x
						a[i*k+j+d+2] = y
					}
				}
			}
		}
		checkPartialProduct(t, a, m, k)
	}
}
