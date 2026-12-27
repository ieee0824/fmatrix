//go:build !armprobe || (paintprobe && zerofastprobe)

package indexpanel

import (
	"slices"
	"testing"
	"unsafe"
)

// The aligned input exercises the packed loads on ARM. Shift the
// operand and the selector stream separately to force the fallback.
func pickZeroAligned[T int8 | byte](n, offset int) []T {
	buf := make([]T, n+6)
	start := int(-uintptr(unsafe.Pointer(&buf[0]))&3) + offset
	return buf[start : start+n : start+n]
}

func TestPickZeroRows(t *testing.T) {
	for _, shape := range [][3]int{
		{64, 56, 8}, {64, 49, 15}, {64, 64, 0}, {1, 1, 0},
		{1, 1, 126}, {65, 48, 7}, {3, 5, 4},
	} {
		left, right, colors := shape[0], shape[1], shape[2]
		k := left + right + colors
		// Each group of four has a different pattern of present
		// colors. Use maximal indices in the last group.
		const total = 64
		a := make([]int8, total*k)
		for row := range total {
			l, r := 19*row%left, 13*row%right
			if row >= total-4 {
				l, r = left-1, right-1
			}
			a[row*k+l] = 1
			a[row*k+left+r] = 1
			if colors > 0 && (row/4)&(1<<(row%4)) != 0 {
				c := row % colors
				if row >= total-4 {
					c = colors - 1
				}
				a[row*k+left+right+c] = 1
			}
		}
		for _, packed := range []bool{false, true} {
			for _, length := range []int{1, 2, 3, 4, 5, 6, 7, 8, 61, 62, 63, 64} {
				p, err := PackPick(a[:length*k], length, k, left, right, packed)
				if err != nil || p.ZeroWorkLen4() != 0 {
					t.Fatal(shape, packed, length, err)
				}
				original := p.code
				for _, shifts := range [][2]int{{0, 0}, {0, 1}, {0, 2}, {0, 3}, {1, 0}, {2, 0}, {3, 0}} {
					p.code = pickZeroAligned[byte](len(original), shifts[0])
					copy(p.code, original)
					b := pickZeroAligned[int8](4*k, shifts[1])
					for col := range k {
						b[4*col], b[4*col+1] = -128, 127
						b[4*col+2], b[4*col+3] = int8(53*col-67), int8(91*col+7)
					}
					before := slices.Clone(b)
					want := make([]int32, 4*length)
					for j, x := range a[:length*k] {
						if x == 1 {
							for lane := range 4 {
								want[4*(j/k)+lane] += int32(b[4*(j%k)+lane])
							}
						}
					}
					const guard = 0x7f8ec131
					buf := make([]int32, len(want)+2)
					for i := range buf {
						buf[i] = guard
					}
					got := buf[1 : len(buf)-1 : len(buf)-1]
					if err := p.MulZero4(got, b, nil); err != nil {
						t.Fatal(shape, packed, length, shifts, err)
					}
					if buf[0] != guard || buf[len(buf)-1] != guard ||
						!slices.Equal(before, b) || !slices.Equal(original, p.code) {
						t.Fatal("guard or input changed", shape, packed, length, shifts)
					}
					for i, x := range got {
						if x != want[i] {
							t.Fatalf("shape=%v packed=%v rows=%d shifts=%v row=%d lane=%d: got %d want %d",
								shape, packed, length, shifts, i/4, i%4, x, want[i])
						}
					}
				}
			}
		}
	}
}

func TestPickZeroShape(t *testing.T) {
	for _, packed := range []bool{false, true} {
		p, err := PackPick([]int8{1, 1, 1}, 1, 3, 1, 1, packed)
		if err != nil {
			t.Fatal(err)
		}
		dst, b := make([]int32, 4), make([]int8, 12)
		for _, q := range []*PickPlan{nil, {}, p} {
			if q.MulZero4(dst[:3], b, nil) != ErrShape || q.MulZero4(make([]int32, 5), b, nil) != ErrShape ||
				q.MulZero4(dst, b[:11], nil) != ErrShape || q.MulZero4(dst, make([]int8, 13), nil) != ErrShape {
				t.Fatal("invalid shape accepted")
			}
		}
		work := []uint32{0x12345678}
		if p.MulZero4(dst, b, work) != nil || work[0] != 0x12345678 {
			t.Fatal("extra work changed")
		}
	}
}
