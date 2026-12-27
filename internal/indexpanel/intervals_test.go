//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

// Try every cut after each occupied position. Each tile is trimmed at
// both ends, independently of the implementation's recurrence.
func intervalOracle(mask uint) (minK, minL, exactK int) {
	n := bits.OnesCount(mask)
	minK, minL, exactK = n, n, n
	var visit func(uint, int, int)
	visit = func(left uint, k, l int) {
		if left == 0 {
			if k < minK || k == minK && l < minL {
				minK, minL = k, l
			}
			if l == n && k < exactK {
				exactK = k
			}
			return
		}
		x := bits.TrailingZeros(left)
		for left != 0 {
			size := bits.TrailingZeros(left) - x + 1
			if size > 4 {
				break
			}
			left &= left - 1
			visit(left, k+1, l+size)
		}
	}
	visit(mask, 0, 0)
	return
}

func TestIntervalOptima(t *testing.T) {
	for mask := uint(0); mask < 1<<12; mask++ {
		k, l, e := intervalOracle(mask)
		for mode := FreeFour; mode <= FewestSlots; mode++ {
			for _, base := range []int{0, 1, 59, 116} {
				var marks [128]uint16
				for j := range 12 {
					marks[base+j] = uint16(mask >> j & 1)
				}
				n := markIntervals(marks[:], mode)
				var slots, used, last int
				var covered [128]bool
				for j, v := range marks {
					if v <= 1 {
						continue
					}
					size := int(v - 1)
					if size > 4 || j+size > 128 || j < last || mode == FreeFour && size != 4 {
						t.Fatalf("range mask=%x mode=%d start=%d n=%d", mask, mode, j, size)
					}
					for x := j; x < j+size; x++ {
						covered[x] = true
					}
					last = j + size
					used++
					slots += size
				}
				for j := range 12 {
					if !covered[base+j] && mask>>j&1 != 0 {
						t.Fatal("uncovered", mask, mode, base, j)
					}
				}
				wantK, wantL := k, l
				switch mode {
				case FreeFour:
					wantL = 4 * k
				case FewestSlots:
					wantK, wantL = e, bits.OnesCount(mask)
				}
				if n != used || used != wantK || slots != wantL {
					t.Fatalf("mask=%x mode=%d got=%d/%d slots=%d want=%d,%d", mask, mode, n, used, slots, wantK, wantL)
				}
			}
		}
	}
}

func TestIntervals(t *testing.T) {
	full := circleBoundary()
	inputs := [][]byte{quotaColumns(1), quotaColumns(2), quotaColumns(31), quotaColumns(63), quotaColumns(257), quotaColumns(4096), full, allQuartetColumns(t)}
	for j := 0; j < 16; j++ {
		inputs = append(inputs, full[(64*j+56)*16:(64*j+57)*16])
	}
	for _, cols := range inputs {
		m := len(cols) / 16
		ref, err := PackFragments(cols, m, 128, 16, 4)
		if err != nil {
			t.Fatal(err)
		}
		var first int
		var fewestB int
		for mode := FreeFour; mode <= FewestSlots; mode++ {
			p, err := PackIntervals(cols, m, 128, 16, mode)
			if err != nil {
				t.Fatal(err)
			}
			if mode == FreeFour {
				first = p.Bytes()
				if p.Bytes() > ref.Bytes() || p.WorkLen4() > ref.WorkLen4() {
					t.Fatal("fixed grew", m)
				}
			} else {
				if mode == FewestIntervals {
					if first != p.Bytes() {
						t.Fatal("wrong minimum count")
					}
					fewestB = p.Bytes() + 4*p.WorkLen4()
				} else if p.Bytes()+4*p.WorkLen4() > fewestB {
					t.Fatal("not compact", m)
				}
				v := p.(*overlapPlan)
				b := make([]int8, 512)
				for i := range b {
					b[i] = int8(i*103 + 5)
				}
				w, oracle := make([]uint32, p.WorkLen4()), make([]uint32, p.WorkLen4())
				v.buildTable(w, b, quotaNative(b, w))
				v.buildTable(oracle, b, false)
				if !slices.Equal(w, oracle) {
					t.Fatal("table differs", m, mode)
				}
			}
			checkNarrowProduct(t, m, cols, p)
		}
	}
	if _, err := PackIntervals(quotaColumns(1), 1, 128, 16, 3); err != ErrShape {
		t.Fatal("bad mode")
	}
	for mode := FreeFour; mode <= FewestSlots; mode++ {
		c := quotaColumns(1)
		c[7] = c[6]
		if _, err := PackIntervals(c, 1, 128, 16, mode); err != ErrShape {
			t.Fatal("duplicate")
		}
	}
}
