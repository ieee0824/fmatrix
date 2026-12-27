//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && duoprobe)

package indexpanel

import (
	"slices"
	"testing"
	"unsafe"
)

func TestDuo(t *testing.T) {
	// Construct tables directly, including short and full alphabets,
	// nonzero off-table starting offsets and zero, odd and even tails.
	for _, count := range []int{2, 4} {
		for _, n := range []int{1, 2, 3, 4, 5, 257, 258} {
			for size := 1; size <= 4; size++ {
				groups := make([]peelTable, count)
				want := make([]int32, 4*n)
				b := make([]int8, 128*4)
				for j := range b {
					b[j] = int8(j*73 + j/7)
					if j%4 == 0 {
						b[j] = -128
					}
					if j%4 == 1 {
						b[j] = 127
					}
				}
				for j := range groups {
					k := []int{size + 1, 256, 9, 11}[j]
					terms, codes := make([]peelMask, k), make([]byte, n)
					for label := range terms {
						for h := range 8 {
							if label>>h&1 != 0 {
								terms[label].set(8*j + h)
							}
						}
					}
					for i := range codes {
						code := (k - 1 + 97*i) % k
						codes[i] = byte(code)
						for h := range 8 {
							if code>>h&1 != 0 {
								for lane := range 4 {
									want[i*4+lane] += int32(b[(8*j+h)*4+lane])
								}
							}
						}
					}
					groups[j] = peelTable{terms, codes}
				}
				p, err := emitPeel(groups, n, 128)
				if err != nil {
					t.Fatal(err)
				}
				original := slices.Clone(p.data)
				w := make([]uint32, p.WorkLen4()+1)
				dst := make([]int32, len(want)+1)
				for mode := DuoBase; mode <= DuoEarly; mode++ {
					q, err := PackDuo(p, mode)
					if err != nil || q.WorkLen4() != p.WorkLen4() || !slices.Equal(q.cuts.data, original) {
						t.Fatal("layout", count, n, mode, err)
					}
					off := len(original) - n*count
					gap := 0
					if mode >= DuoPad {
						gap = (-off) & 3
						if uintptr(unsafe.Pointer(&q.cuts.data[off]))&3 != 0 {
							t.Fatal("alignment", off, mode)
						}
					}
					if q.Bytes() != len(original)+gap {
						t.Fatal("space")
					}
					for i := range w {
						w[i] = 0x55555555
					}
					for i := range dst {
						dst[i] = -12345678
					}
					if err := q.Mul4(dst[:len(want)], b, w); err != nil || !slices.Equal(dst[:len(want)], want) ||
						dst[len(want)] != -12345678 || w[len(w)-1] != 0x55555555 {
						t.Fatal("output", count, n, mode, err)
					}
					if q.Mul4(dst, b, w) != ErrShape || q.Mul4(dst[:len(want)], b[1:], w) != ErrShape ||
						q.Mul4(dst[:len(want)], b, w[2:]) != ErrShape {
						t.Fatal("limits")
					}
					if n == 257 && size == 4 && testing.AllocsPerRun(4, func() { _ = q.Mul4(dst[:len(want)], b, w) }) != 0 {
						t.Fatal("allocation")
					}
				}
				if !slices.Equal(p.data, original) {
					t.Fatal("mutated source")
				}
				if _, err := PackDuo(p, 255); err != ErrShape {
					t.Fatal("mode")
				}
			}
		}
	}
}

func TestDuoInvalid(t *testing.T) {
	for _, p := range []*BitCutPlan{nil, {}, {m: 3, k: 128, data: []byte{0, 0, 0, 0, 0}}, {m: 3, k: 128, data: []byte{2, 0, 0, 0, 0}}} {
		if _, err := PackDuo(p, DuoBase); err != ErrShape {
			t.Fatal("table count")
		}
	}
	var q *DuoPlan
	if q.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
