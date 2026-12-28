package tritcarry

import (
	"slices"
	"testing"
)

// nearestCode rounds the magnitude once and negates the original sign.
// Keep it independent of encode's nonnegative bias and the NEON scale.
func nearestCode(x int) int8 {
	if x < 0 {
		return int8((-256*x + 121) / 243)
	}
	return -int8((256*x + 121) / 243)
}

func TestPackCarryState(t *testing.T) {
	var seen [256]bool
	for x := -121; x <= 121; x++ {
		want := nearestCode(x)
		if encode(x) != want || int8((-4315*x+2048)>>12) != want || seen[uint8(want)] {
			t.Fatalf("x=%d code=%d", x, want)
		}
		seen[uint8(want)] = true
		y, q := 0, want
		for range 5 {
			next := q * 3
			num := int(next) - 3*int(q)
			if num%256 != 0 || num < -256 || num > 256 {
				t.Fatal(x, "carry", num)
			}
			y = 3*y + num/256
			q = next
		}
		if x != y {
			t.Fatal(x, y)
		}
	}
}

// Every 243 consecutive columns contain every possible group in each
// parity. The order differs both between parities and between strips.
func carryPanel(m, k int) ([]int8, []int8) {
	a, want := make([]int8, m*k), make([]int8, m*k/5)
	for i := 0; i < m; i += 10 {
		for col := range k {
			for r := range 2 {
				z := (col*(1+6*r) + i*37 + r*103) % 243
				at := i*k/5 + 16*(col/8) + 8*r + col%8
				want[at] = nearestCode(z - 121)
				for d := 4; d >= 0; d-- {
					a[(i+2*d+r)*k+col] = int8(z%3) - 1
					z /= 3
				}
			}
		}
	}
	return a, want
}

func TestPackCarryLayout(t *testing.T) {
	for _, shape := range [][2]int{{10, 128}, {10, 256}, {20, 384}, {30, 1024}, {10, MaxInner}} {
		m, k := shape[0], shape[1]
		a, want := carryPanel(m, k)
		saved := slices.Clone(a)
		p, err := Pack(a, m, k)
		if err != nil || !slices.Equal(p.data, want) || p.Bytes() != len(want) || p.BackingBytes() != len(want) {
			t.Fatal("plan", m, k, err)
		}
		old := make([]int8, len(want))
		if !packGo(old, a, m, k) || !slices.Equal(old, want) || !slices.Equal(saved, a) {
			t.Fatal("portable", m, k)
		}
	}
}
