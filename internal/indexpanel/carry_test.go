//go:build !armprobe || routeprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"os"
	"testing"
)

// Prices alone cannot catch a stale raw flag after extending left.
// Include both signed extrema and two column-dependent coordinates.
func checkCarryProduct(t *testing.T, x []shiftMask, p *TranslatePlan) {
	t.Helper()
	b := make([]int8, 4*p.k)
	for j := range p.k {
		b[4*j], b[4*j+1] = -128, 127
		b[4*j+2], b[4*j+3] = int8(91*j+17), int8(37*j+221)
	}
	dst := make([]int32, 4*len(x))
	if err := p.Mul4(dst, b, nil); err != nil {
		t.Fatal(err)
	}
	for i, row := range x {
		var want [4]int32
		for limb, mask := range row {
			for mask != 0 {
				j := 64*limb + bits.TrailingZeros64(mask)
				for c := range want {
					want[c] += int32(b[4*j+c])
				}
				mask &= mask - 1
			}
		}
		if got := [4]int32(dst[i*4:]); got != want {
			t.Fatalf("row %d: got %v want %v", i, got, want)
		}
	}
}

func checkCarry(t *testing.T, x []shiftMask, k, budget int, want shiftPrice) FenceSearch {
	t.Helper()
	p, s := carryPlan(x, k, budget)
	if p == nil || s.Path != "carry" || s.Tests > budget ||
		s.Tests < s.Parents+s.Extensions || s.Bytes != want.size || s.Adds != want.adds ||
		s.Lower != s.Bytes || s.LowerAdds != s.Adds || p.Bytes() != s.Bytes ||
		p.Stats().Adds != s.Adds {
		t.Fatalf("m=%d k=%d: report %+v, want %+v", len(x), k, s, want)
	}
	checkCarryProduct(t, x, p)
	return s
}

func TestCarryAll(t *testing.T) {
	maxRows, trials := 6, 96
	if os.Getenv("FMATRIX_STEPS") == "full" {
		maxRows, trials = 8, 512
	}
	for m := 1; m <= maxRows; m++ {
		x := make([]shiftMask, m)
		for _, high := range []uint64{0, 252} {
			for v := 0; v < 1<<(2*m); v++ {
				for i := range x {
					x[i][0] = high | uint64(v>>(2*i)&3)
				}
				checkCarry(t, x, 8, 100000, checkPriceAll(x, 2))
			}
		}
	}
	for _, high := range []uint64{0, 252} {
		for v := range 256 {
			x := make([]shiftMask, 12)
			for i := range x {
				x[i][0] = high | uint64(v>>(2*(i%4))&3)
			}
			checkCarry(t, x, 8, 100000, checkPriceAll(x, 2))
		}
	}
	rng := rand.New(rand.NewPCG(947, 953))
	for trial := range trials {
		x := make([]shiftMask, 7+rng.IntN(37))
		for i := range x {
			x[i] = shiftMask{rng.Uint64(), rng.Uint64()}
			switch trial % 6 {
			case 0:
				x[i] = shiftMask{x[i][0] & 7, x[i][1] & 3}
			case 1:
				if i&1 != 0 {
					x[i] = x[i-1]
				}
			case 2, 3:
				if i >= (len(x)+1)/2 {
					x[i] = x[len(x)-1-i]
					if trial%6 == 3 {
						x[i] = shiftMask{^x[i][0], ^x[i][1]}
					}
				}
			case 4:
				x[i] = shiftMask{uint64(i % 3), 1 << 63}
			case 5:
				if i >= 4 {
					x[i] = x[i%4]
					if (i/4)&1 != 0 {
						x[i] = shiftMask{^x[i][0], ^x[i][1]}
					}
				}
			}
		}
		checkCarry(t, x, 128, 1000000, checkPriceAll(x, 2))
	}
}

func TestCarryEdgesAndBudget(t *testing.T) {
	for _, masks := range [][]uint64{
		{1, 15, 29, 0, 14, 28},               // a direct list becomes an empty anchor
		{7, 135, 248, 142, 7, 120, 14},       // first anchor and direct lower bounds differ
		{120, 248, 121, 250, 124, 0, 125, 2}, // two mixed flags change order
		{96, 97, 98, 127, 126, 125},          // subtraction is necessary
		{2, 2, 62, 62, 49, 1, 14, 14, 1},     // second difference, forward
		{2, 2, 49, 62, 62, 1, 14, 14, 1},     // second difference, reverse
		{0, 0, 7, 6, 3, 3, 2},                // two plausible edges do not align
		{255, 255, 255, 255, 255, 255, 255, 255, 255},
	} {
		x := make([]shiftMask, len(masks))
		for i, m := range masks {
			x[i][0] = m
		}
		want := checkPriceAll(x, 2)
		s := checkCarry(t, x, 8, 100000, want)
		for budget := 0; budget < s.Tests; budget++ {
			p, less := carryPlan(x, 8, budget)
			if p != nil || (budget == 0 && less.Tests != 0) ||
				(budget != 0 && less.Tests != budget+1) {
				t.Fatal(masks, budget, less)
			}
		}
		if v := checkCarry(t, x, 8, s.Tests, want); v != s {
			t.Fatal(masks, s, v)
		}
	}
}

// ROUND2 section 5.1. Every final row has appeared, but the only
// aligned long parent is in the middle block and costs two entries.
func TestCarryLeft(t *testing.T) {
	for _, n := range []int{15, 99, 21843} {
		if n > 99 && os.Getenv("FMATRIX_STEPS") != "full" {
			continue
		}
		x := make([]shiftMask, 3*n)
		for i := range n {
			var row shiftMask
			for j := range 13 {
				c := (i%3)*26 + 2*j + ((i / 3) >> j & 1)
				row[c>>6] |= uint64(1) << (c & 63)
			}
			x[n+i], x[2*n+i] = row, row
			x[n+i][1] |= 1 << 14
			x[2*n+i][1] |= 1 << 15
		}
		for i := range n {
			x[i] = x[2*n+(4*i)%n]
		}
		want := shiftPrice{30*n + 8, 29*n + 2}
		if n == 15 && checkPriceAll(x, 2) != want {
			t.Fatal("left oracle")
		}
		s := checkCarry(t, x, 80, 24*len(x), want)
		if s.Hits < n-3 || s.Parents > 6 || s.Extensions > n+8 {
			t.Fatal(n, s)
		}
	}
}

// ROUND2 section 5.2. The repeated zero difference has a long list.
// The next physical difference has one disjoint candidate, whose
// neighbours do not align. The 9362-block case ends at row 65534.
func TestCarryRare(t *testing.T) {
	for _, n := range []int{4, 48, 9362} {
		if n > 48 && os.Getenv("FMATRIX_STEPS") != "full" {
			continue
		}
		x := make([]shiftMask, 7*n+1)
		x[4*n][0] = 1
		want := shiftPrice{10*n + 2, 5*n + 1}
		i := 0
		for a := 0; a < 32 && i < n; a++ {
			for b := a + 1; b < 32 && i < n; b++ {
				for c := b + 1; c < 32 && i < n; c++ {
					for bank := 0; bank < 2 && i < n; bank++ {
						var row shiftMask
						for _, id := range []int{a, b, c} {
							j := 5 + 32*bank + id
							row[j>>6] |= uint64(1) << (j & 63)
						}
						x[4*i] = row
						x[4*i][0] |= 30
						x[4*i+1][0] = 31
						tag := uint64(i<<1 | (1 - bits.OnesCount(uint(i))%2))
						x[4*i+2][1], x[4*i+3][1] = tag<<5, tag<<20
						for _, v := range x[4*i : 4*i+4] {
							want = want.plus(shiftLiteralPrice(v))
						}
						j := 4*n + 1 + 3*i
						x[j], x[j+1], x[j+2] = row, row, shiftMask{1}
						i++
					}
				}
			}
		}
		if i != n || n == 4 && checkPriceAll(x, 2) != want {
			t.Fatal("rare oracle", n, i, want)
		}
		s := checkCarry(t, x, 99, 24*len(x), want)
		if s.Parents > 6*n {
			t.Fatal(n, s)
		}
	}
}
