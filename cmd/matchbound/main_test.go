package main

import (
	"math/big"
	"math/bits"
	"testing"
)

// Direct matching, independent of the subset counters.
func unmatched(row []uint32) int {
	var owner [slots]int
	for i := range owner {
		owner[i] = -1
	}
	var seen uint32
	var augment func(int) bool
	augment = func(i int) bool {
		for s := row[i]; s != 0; s &= s - 1 {
			bit := s & -s
			if seen&bit != 0 {
				continue
			}
			seen |= bit
			v := bits.TrailingZeros32(s)
			if owner[v] < 0 || augment(owner[v]) {
				owner[v] = i
				return true
			}
		}
		return false
	}
	var lost int
	for i := range row {
		seen = 0
		if !augment(i) {
			lost++
		}
	}
	return lost
}

func TestDictionary(t *testing.T) {
	var used [slots]uint16
	for j := 0; j < columns; j++ {
		mask := choices(j)
		if bits.OnesCount32(mask) != banks || mask>>slots != 0 {
			t.Fatal(j, mask)
		}
		for b := 0; b < banks; b++ {
			if bits.OnesCount32(mask>>(b*width)&((1<<width)-1)) != 1 {
				t.Fatal(j, b)
			}
		}
		q := j / width
		for m := mask; m != 0; m &= m - 1 {
			i := bits.TrailingZeros32(m)
			if q >= 15 || used[i]&(1<<q) != 0 {
				t.Fatal("colliding or reserved index", i, j)
			}
			used[i] |= 1 << q
		}
	}
	for s, v := range used {
		if v != 0x3fff && v != 0x7fff {
			t.Fatal(s, v)
		}
	}
}

func TestWitnesses(t *testing.T) {
	for _, tc := range []struct {
		support []int
		mask    uint32
		gap     int
	}{
		{[]int{1, 9, 45, 46, 54, 82, 90, 118, 126}, 0x038c403, 1},
		{[]int{1, 2, 9, 10, 37, 38, 45, 46, 54, 74, 82, 83, 90, 110, 118, 119}, 0x03ccc07, 5},
	} {
		var neighbors uint32
		var row []uint32
		for _, j := range tc.support {
			row = append(row, choices(j))
			neighbors |= choices(j)
		}
		if neighbors != tc.mask || unmatched(row) != tc.gap {
			t.Fatal(tc)
		}
	}
}

// Two slots per bank, eight triples, two extra copies of one triple.
// Enumerate all row supports directly, including those without a perfect match.
func TestSmall(t *testing.T) {
	var masks []uint32
	for x := 0; x < 8; x++ {
		masks = append(masks, 1<<(x&1)|1<<(2+((x>>1)&1))|1<<(4+(x>>2)))
	}
	masks = append(masks, masks[0], masks[0])
	h := enumerate(masks, 2, 6, nil)
	var direct [7][columns + 1]uint64
	for b := uint32(0); b < 1<<6; b++ {
		var n int
		for _, x := range masks {
			if x&^b == 0 {
				n++
			}
		}
		direct[bits.OnesCount32(b)][n]++
	}
	var exact [7][11]uint64
	for subset := 0; subset < 1<<len(masks); subset++ {
		var row []uint32
		var near uint32
		for i, mask := range masks {
			if subset&(1<<i) != 0 {
				row = append(row, mask)
				near |= mask
			}
		}
		exact[bits.OnesCount32(near)][len(row)]++
		var gap int
		for b := uint32(0); b < 1<<6; b++ {
			n := -bits.OnesCount32(b)
			for _, x := range row {
				if x&^b == 0 {
					n++
				}
			}
			gap = max(gap, n)
		}
		if gap != unmatched(row) {
			t.Fatal("gap", subset, gap)
		}
	}
	for b, counts := range direct {
		if counts != h[b].count {
			t.Fatal("histogram", b)
		}
		for size, n := range exact[b] {
			if exactNeighbors(&h, 6, b, size).Cmp(number(n)) != 0 {
				t.Fatal("inversion", b, size)
			}
		}
	}
}

func TestConvexBound(t *testing.T) {
	for _, c := range []struct {
		slots, b int
		expected string
	}{
		{27, 14, "2177/150"}, {27, 15, "329/18"}, {28, 15, "683/45"},
	} {
		var sum big.Rat
		for r := 0; r <= c.slots; r++ {
			// Verify the supporting line through r=3,4, including r=0
			// (an unrepresented column).
			f := func(i int) *big.Rat { return new(big.Rat).SetFrac(choose(c.b, i), choose(c.slots, i)) }
			l := new(big.Rat).Add(new(big.Rat).Mul(f(3), big.NewRat(int64(4-r), 1)), new(big.Rat).Mul(f(4), big.NewRat(int64(r-3), 1)))
			if f(r).Cmp(l) < 0 {
				t.Fatal("support", c, r)
			}
			num := 0
			if r == 3 {
				num = 4*columns - 15*c.slots
			}
			if r == 4 {
				num = 15*c.slots - 3*columns
			}
			sum.Add(&sum, new(big.Rat).Mul(f(r), big.NewRat(int64(num), 1)))
		}
		if sum.RatString() != c.expected {
			t.Fatal("mean", c, sum.RatString())
		}
	}
}

func TestFullWitnessSupports(t *testing.T) {
	if testing.Short() {
		t.Skip("enumerates every slot subset of size at most 15")
	}
	masks := make([]uint32, columns)
	for j := range masks {
		masks[j] = choices(j)
	}
	rare := rareCases{worst: make(map[set]bool)}
	h := enumerate(masks, width, degree-1, &rare)
	for b, want := range []int{0, 0, 0, 1, 2, 3, 6, 7, 10, 12, 15, 18, 21, 24, 28, 32} {
		if h[b].max != want || bits.OnesCount32(h[b].mask) != b {
			t.Fatal("extrema", b, h[b].max, want)
		}
	}
	verify := func(s set, gap int) {
		var row []uint32
		for s.size() != 0 {
			row = append(row, choices(s.pop()))
		}
		if unmatched(row) != gap {
			t.Fatal("wrong unmatched count", row, gap)
		}
	}
	if len(rare.worst) != 1404 {
		t.Fatal("worst cases", len(rare.worst))
	}
	checkRelabelBound(t, h)
	checkWorstRelabel(t, rare.worst)
	for s := range rare.worst {
		if s.size() != degree {
			t.Fatal("wrong row degree")
		}
		verify(s, 5)
	}
	seen := make(map[set]bool)
	var counts [11]int
	for _, s := range rare.short {
		if seen[s] {
			t.Fatal("duplicate support")
		}
		seen[s] = true
		counts[s.size()]++
		verify(s, 1)
	}
	if counts[9] != 65 || counts[10] != 1474 {
		t.Fatal("short witnesses", counts)
	}
}
