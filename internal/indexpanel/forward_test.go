//go:build !armprobe || routeprobe

package indexpanel

import (
	"math/rand/v2"
	"os"
	"testing"
)

// checkShiftPrefix compares the integer coefficients one by one.
// A long reference always contains a disjoint length-five reference.
func forwardHasFive(x []shiftMask) bool {
	for t := 5; t+5 <= len(x); t++ {
		for q := 0; q+5 <= t; q++ {
			for h := 1; h <= 2; h++ {
				for flags := 0; flags < 4; flags++ {
					p := q + 2*(flags&2)
					if checkShiftPrefix(x, t, p, h, flags, len(x)) >= 5 {
						return true
					}
				}
			}
		}
	}
	return false
}

func checkForwardProduct(t *testing.T, x []shiftMask, p *TranslatePlan) {
	t.Helper()
	b := make([]int8, 4*p.k)
	for i := range b {
		b[i] = int8(i*131 + (i>>8)*17 - 128)
	}
	dst := make([]int32, 4*len(x))
	if err := p.Mul4(dst, b, nil); err != nil {
		t.Fatal(err)
	}
	for i, row := range x {
		for c := 0; c < 4; c++ {
			var want int32
			for j := 0; j < p.k; j++ {
				if row[j>>6]>>(j&63)&1 != 0 {
					want += int32(b[4*j+c])
				}
			}
			if dst[4*i+c] != want {
				t.Fatal(i, c, dst[4*i+c], want, row)
			}
		}
	}
}

func checkForward(t *testing.T, x []shiftMask, k int) {
	t.Helper()
	p, s := forwardPlan(x, k, 1000000)
	if s.Tests != s.Parents+s.Extensions || s.Extensions > 6*s.Hits || s.Hits > s.Parents {
		t.Fatal("accounting", x, s)
	}
	if forwardHasFive(x) {
		if p != nil || s.Path != "" || s.Extensions == 0 {
			t.Fatal("missed long reference", x, s)
		}
		return
	}
	want := checkPriceAll(x, 2)
	if p == nil || s.Path != "forward" || s.Bytes != want.size || s.Adds != want.adds ||
		s.Lower != want.size || s.LowerAdds != want.adds || p.Bytes() != want.size || p.Stats().Adds != want.adds {
		t.Fatal("short optimum", x, s, want)
	}
	checkForwardProduct(t, x, p)
}

func TestForwardAll(t *testing.T) {
	for _, fixed := range []uint64{0, 240} {
		for _, r := range []struct{ rows, width int }{{6, 2}, {10, 1}} {
			x := make([]shiftMask, r.rows)
			for code := 0; code < 1<<(r.rows*r.width); code++ {
				for i := range x {
					x[i][0] = fixed | (uint64(code) >> (i * r.width) & (1<<r.width - 1))
				}
				checkForward(t, x, 8)
			}
		}
	}
}

func TestForwardCases(t *testing.T) {
	for _, tc := range []struct {
		x          []shiftMask
		size, adds int
	}{
		{[]shiftMask{{0}}, 1, 0},
		{[]shiftMask{{248}, {249}, {250}, {252}, {253}, {254}}, 27, 21},
		// The best two-row suffix reads backward with addition.
		// Extending it to three rows needs subtraction and forward order.
		{[]shiftMask{{96}, {97}, {98}, {127}, {126}, {125}}, 24, 18},
		// The last difference and the four-row copy start on opposite phases.
		{[]shiftMask{{120}, {248}, {121}, {250}, {124}, {0}, {125}, {2}}, 32, 25},
	} {
		p, s := forwardPlan(tc.x, 8, 3*len(tc.x))
		if p == nil || s.Bytes != tc.size || s.Adds != tc.adds {
			t.Fatal(tc, s)
		}
		for m := 1; m <= len(tc.x); m++ {
			checkForward(t, tc.x[:m], 8)
		}
	}
	// At ten rows a disjoint five-row source must end exactly at
	// the start of the child. The last two cases require period two.
	for _, x := range [][]shiftMask{
		{{0}, {1}, {2}, {3}, {4}, {0}, {1}, {2}, {3}, {4}},
		{{0}, {1}, {2}, {3}, {4}, {4}, {3}, {2}, {1}, {0}},
		{{0}, {1}, {2}, {3}, {4}, {8}, {17}, {10}, {19}, {12}},
		{{0}, {1}, {2}, {3}, {4}, {12}, {19}, {10}, {17}, {8}},
	} {
		if !forwardHasFive(x) {
			t.Fatal("fixture", x)
		}
		checkForward(t, x[:9], 5)
		checkForward(t, x, 5)
	}
}

func TestForwardBudget(t *testing.T) {
	x := make([]shiftMask, 10)
	if p, s := forwardPlan(x, 1, 0); p != nil || s != (FenceSearch{}) {
		t.Fatal("zero budget", s)
	}
	// At m=9 there are 21+10 disjoint pairs of shortest windows.
	// Both directions extend to lengths 3,4 (h=1) and 4 (h=2).
	p, s := forwardPlan(x[:9], 1, 31)
	if p == nil || s.Parents != 31 || s.Hits != 31 || s.Extensions != 32 || s.Tests != 63 {
		t.Fatal("exact budget", s)
	}
	if p, s := forwardPlan(x[:9], 1, 30); p != nil || s.Parents != 31 || s.Hits != 30 ||
		s.Tests != s.Parents+s.Extensions || s.Tests > 7*30+1 {
		t.Fatal("exhaustion", s)
	}
	if p, s := forwardPlan(x, 1, 100); p != nil || s.Parents > 100 || s.Extensions == 0 || s.Tests > 7*s.Parents {
		t.Fatal("five, even if literals win", s)
	}
	// A bucket hit with a different mask must not create a reference.
	y := []shiftMask{{0}, {1}, {0}, {9}}
	p, s = forwardPlan(y, 4, 1)
	if p == nil || s.Parents != 1 || s.Hits != 0 || s.Tests != 1 || p.Stats().Literals != 4 {
		t.Fatal("false hit", s)
	}
}

func TestForwardRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1031, 2707))
	for z := 0; z < 180; z++ {
		x := make([]shiftMask, 5+r.IntN(25))
		for i := range x {
			v := r.Uint64() & 7
			x[i] = shiftMask{v | 1<<63, 1<<63 | v<<10}
			if i >= 3 && z%3 == 0 {
				x[i] = x[i-3]
			}
			if z%3 == 1 {
				x[i] = shiftMask{r.Uint64(), r.Uint64()}
			}
		}
		checkForward(t, x, 128)
	}
}

func TestForwardLastRow(t *testing.T) {
	m := 257
	if os.Getenv("FMATRIX_STEPS") == "full" {
		m = 65535
	}
	// Distinct absolute first differences identify adjacent pairs.
	// The two parity-specific copies do the same at distance two.
	zig := func(i int) uint64 {
		if i&1 == 0 {
			return uint64(i / 2)
		}
		return 65535 - uint64(i/2)
	}
	r := rand.New(rand.NewPCG(44, 17))
	x := make([]shiftMask, m)
	for i := range x {
		x[i] = shiftMask{r.Uint64(), zig(i) | zig(i/2)<<(16+16*(i&1)) | 1<<63}
	}
	p, s := forwardPlan(x, 128, 3*m)
	if p == nil || s.Hits != 0 || p.Stats().Literals != m || s.Tests > 3*m {
		t.Fatal("one compact literal span", m, s)
	}
	copy(x[m-4:], x[m-8:m-4])
	p, s = forwardPlan(x, 128, 3*m)
	if p == nil || p.Stats().Longest != 4 || s.Hits == 0 {
		t.Fatal("late winning reference", m, s)
	}
	checkForwardProduct(t, x, p)
}
