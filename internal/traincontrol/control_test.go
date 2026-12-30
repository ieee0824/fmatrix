package traincontrol

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// A literal gate oracle. Compare every physical restriction directly
// with every earlier one in both orientations, then multiply each
// sample independently. It has no dictionary, bitmap or prefix table.
func slowGate(a []int64, m, d int, x []int64, w int, fee uint32, l, t, r int) uint64 {
	var price uint64
rows:
	for i := range m {
		row := a[i*d:][:d]
		left, right := false, false
		for j := l; j < r; j++ {
			if row[j] != 0 {
				if j < t {
					left = true
				} else {
					right = true
				}
			}
		}
		if !left || !right {
			continue
		}
		for h := 0; h < i; h++ {
			equal, opposite := true, true
			for j := l; j < r; j++ {
				equal = equal && row[j] == a[h*d+j]
				opposite = opposite && uint64(row[j])+uint64(a[h*d+j]) == 0
			}
			if equal || opposite {
				continue rows
			}
		}
		price += uint64(fee)
		for b := range w {
			var u, v uint64
			for j := l; j < t; j++ {
				u += uint64(row[j]) * uint64(x[j*w+b])
			}
			for j := t; j < r; j++ {
				v += uint64(row[j]) * uint64(x[j*w+b])
			}
			if u != 0 {
				price++
			}
			if v != 0 {
				price++
			}
			if u != 0 && v != 0 {
				price++
			}
		}
	}
	return price
}

func checkExact(t *testing.T, a []int64, m, d int, x []int64, w int, fee uint32) {
	t.Helper()
	aa, xx := slices.Clone(a), slices.Clone(x)
	got, cut, err := Exact(a, m, d, x, w, fee)
	if err != nil || len(cut) != d*d || !slices.Equal(a, aa) || !slices.Equal(x, xx) {
		t.Fatal("shape or input mutation", m, d, w, err)
	}
	dp := make([]uint64, d*d)
	for size := 2; size <= d; size++ {
		for l := 0; l+size <= d; l++ {
			r := l + size
			idx := l*d + r - 1
			s := cut[idx]
			if s <= l || s >= r {
				t.Fatal("invalid cut", l, r, s, cut)
			}
			var chosen uint64
			for k := l + 1; k < r; k++ {
				cost := dp[l*d+k-1] + dp[k*d+r-1] + slowGate(a, m, d, x, w, fee, l, k, r)
				if k == l+1 || cost < dp[idx] {
					dp[idx] = cost
				}
				if k == s {
					chosen = cost
				}
			}
			if chosen != dp[idx] {
				t.Fatalf("[%d,%d) cut %d costs %d, minimum %d, A=%v X=%v fee=%d", l, r, s, chosen, dp[idx], a, x, fee)
			}
		}
	}
	if got != dp[d-1] {
		t.Fatalf("price %d, want %d, A=%v X=%v fee=%d", got, dp[d-1], a, x, fee)
	}
}

func TestExactSpecial(t *testing.T) {
	const z = -1 << 63
	// The two rows agree on a self-negative first term. They are
	// opposites globally. The second lane has a zero product even
	// though both operands are nonzero.
	x := []int64{1, 2, 0, 1, 0, 7}
	a := []int64{z, 1, z, -1}
	got, cut, err := Exact(a, 2, 2, x, 3, 17)
	if err != nil || got != 21 || cut[1] != 1 {
		t.Fatal("opposites or zero product", got, cut, err)
	}
	got, cut, err = Exact([]int64{1, 1, -1}, 1, 3, []int64{1, -1, 1}, 1, 0)
	if err != nil || got != 4 || cut[2] != 2 {
		t.Fatal("cancellation charged at wrong gate", got, cut, err)
	}
	// All samples vanish. Every binary gate still pays the fee once.
	got, cut, err = Exact([]int64{1, 1, 1, 1, 1}, 1, 5, make([]int64, 5*129), 129, ^uint32(0))
	if err != nil || got != 4*uint64(^uint32(0)) || cut[4] != 2 {
		t.Fatal("static fee or balanced tie", got, cut, err)
	}
	checkExact(t, []int64{1}, 1, 1, []int64{-9}, 1, 7)
	checkExact(t, []int64{1, 0, 0, 0, 0, z, 0, 0, 0}, 3, 3, []int64{1, 8, 9}, 1, 7)
	checkExact(t, make([]int64, 6), 2, 3, make([]int64, 6), 2, 7)
}

func TestExactOverlappingExtensions(t *testing.T) {
	// The restriction (5,0,-7) at columns 2..4 occurs at different
	// left and right extents. One rectangle is dominated and another
	// is an exact duplicate up to sign. Column 7 is inactive.
	a := []int64{
		0, 0, 5, 0, -7, 11, 0, 0,
		3, 0, -5, 0, 7, 0, 13, 0,
		0, 2, 5, 0, -7, 0, 0, 0,
		0, -3, 5, 0, -7, 19, 0, 0,
		0, 0, -5, 0, 7, -11, 0, 0,
		0, 0, 1, -1, 0, 0, 0, 0,
		0, 0, 0, 0, 0, 0, 0, 1,
	}
	for _, w := range []int{1, 2, 63, 64, 65, 127, 128, 129} {
		x := make([]int64, 8*w)
		for i := range x {
			x[i] = int64((i*11+i/w)%7 - 3)
		}
		checkExact(t, a, 7, 8, x, w, 0)
		checkExact(t, a, 7, 8, x, w, 13)
	}
}

func TestExactRandom(t *testing.T) {
	g := rand.New(rand.NewPCG(4733, 318))
	words := [...]int64{0, 0, 0, 0, 0, 1, 1, -1, 2, -3, -1 << 63, 1 << 62, 1<<63 - 1}
	pick := func() int64 {
		if g.IntN(17) == 0 {
			return int64(g.Uint64())
		}
		return words[g.IntN(len(words))]
	}
	for trial := range 320 {
		m, d, w := 1+g.IntN(9), 1+g.IntN(9), 1+g.IntN(6)
		if trial%11 == 0 {
			w = 63 + g.IntN(67)
		}
		a, x := make([]int64, m*d), make([]int64, d*w)
		for i := range a {
			a[i] = pick()
			if i >= d && g.IntN(4) == 0 {
				a[i] = -a[i-d]
			}
		}
		if trial%3 == 0 && m >= 2 {
			for j := 1; j+1 < d; j++ {
				a[j+d] = -a[j]
			}
		}
		for i := range x {
			x[i] = pick()
		}
		fee := uint32(g.IntN(4))
		if trial%13 == 0 {
			fee = ^uint32(0)
		}
		checkExact(t, a, m, d, x, w, fee)
	}
}

func TestExactLimits(t *testing.T) {
	for _, size := range [][3]int{{0, 1, 1}, {1, 0, 1}, {1, 1, 0}, {-1, 3, 2}, {2, 4, 3}, {1, 1, 2}} {
		if _, cut, err := Exact([]int64{1}, size[0], size[1], []int64{1}, size[2], 1); err != errShape || cut != nil {
			t.Fatal("accepted dimensions", size, err)
		}
	}
	// Reject oversized d*d without allocating the split table.
	wide := make([]int64, 1<<16)
	if _, cut, err := Exact(wide, 1, len(wide), wide, 1, 1); err != errSize || cut != nil {
		t.Fatal("split limit", err)
	}
}
