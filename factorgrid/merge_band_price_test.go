package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Direct row comparison. The key of a pair includes both positions and
// both coefficients. Never use event ranks or the interval optimizer here.
func checkMergeBandPrices(t *testing.T, a []int64, d int, rng *rand.Rand) {
	t.Helper()
	type pair struct {
		i, j int
		u, v int64
	}
	r := len(a) / d
	base := map[pair]bool{}
	var e []mergeEntry
	for y := range r {
		i := -1
		row := a[y*d : (y+1)*d]
		for j, v := range row {
			if v == 0 {
				continue
			}
			if i >= 0 {
				base[pair{i, j, row[i], v}] = true
			}
			e = append(e, mergeEntry{j, y, v})
			i = j
		}
	}
	rng.Shuffle(len(e), func(i, j int) { e[i], e[j] = e[j], e[i] })
	before := slices.Clone(e)
	slow := func(l, k, h int) int {
		seen := map[pair]bool{}
		count := 0
		for y := range r {
			row := a[y*d : (y+1)*d]
			i, j := k-1, k
			for i >= l && row[i] == 0 {
				i--
			}
			for j < h && row[j] == 0 {
				j++
			}
			if i < l || j == h {
				continue
			}
			seen[pair{i, j, row[i], row[j]}] = true
			distinct := true
			for p := range y {
				if slices.Equal(row[l:h], a[p*d+l:p*d+h]) {
					distinct = false
					break
				}
			}
			if distinct {
				count++
			}
		}
		return count - len(seen)
	}
	type cut struct{ l, k, h int }
	var order []cut
	want := make(map[cut]int)
	for h := 2; h <= d; h++ {
		for l := h - 2; l >= 0; l-- {
			for k := h - 1; k > l; k-- {
				c := cut{l, k, h}
				order = append(order, c)
				want[c] = slow(l, k, h)
			}
		}
	}
	for b := 2; b <= d; b++ {
		var got []cut
		p := mergeBandPrices(d, r, b, e, func(l, k, h, g int) {
			c := cut{l, k, h}
			v, ok := want[c]
			if !ok || v != g {
				t.Fatalf("small d=%d b=%d split=%v got=%d want=%d A=%v", d, b, c, g, v, a)
			}
			got = append(got, c)
		})
		if p.base != len(base) || !slices.Equal(e, before) {
			t.Fatal("mandatory pair count or modified entries", d, b, p.base, len(base), e, before)
		}
		next := 0
		for _, c := range order {
			l, k, h := c.l, c.k, c.h
			if k-l < b && h-k < b {
				if next >= len(got) || got[next] != c {
					t.Fatal("small order", d, b, c, next, got)
				}
				next++
				continue
			}
			x, y := l, h
			if k-l >= b {
				x = 0
			}
			if h-k >= b {
				y = d
			}
			low := want[cut{max(l, k-b), k, min(h, k+b)}]
			high := want[cut{x, k, y}]
			lo, hi := p.price(l, k, h)
			if lo != low || hi != high || lo < 0 || lo > want[c] || hi < want[c] {
				t.Fatalf("large d=%d b=%d split=%v got=(%d,%d) want=(%d,%d) true=%d A=%v",
					d, b, c, lo, hi, low, high, want[c], a)
			}
		}
		if next != len(got) {
			t.Fatal("extra callbacks", d, b, next, got)
		}
	}
}

func TestMergeBandPrices(t *testing.T) {
	rng := rand.New(rand.NewPCG(353, 89))
	check := func(a []int64, d int) { checkMergeBandPrices(t, a, d, rng) }
	check(nil, 2)
	check(make([]int64, 36), 9)
	check([]int64{
		-1 << 63, 0, 7, 0, 0, -3, 0, 1<<63 - 1,
		-1 << 63, 0, 7, 0, 0, -3, 0, 1<<63 - 1,
		0, 0, 7, 0, 0, -3, 0, 1<<63 - 1,
		-1 << 63, 0, 7, 0, 0, -3, 0, 0,
		0, 0, -7, 0, 0, -3, 0, 0,
		0, 0, 7, 0, 0, 3, 0, 0,
		0, 0, 0, 0, 0, 3, 0, 0,
	}, 8)
	for d := 2; d <= 7; d++ {
		for r := 1; d*r <= 8; r++ {
			a := make([]int64, d*r)
			for mask := 0; mask < 1<<len(a); mask++ {
				for i := range a {
					a[i] = int64(mask>>i) & 1
				}
				check(a, d)
			}
		}
	}
	for trial := range 120 {
		d, r := 2+rng.IntN(11), 1+rng.IntN(11)
		a := make([]int64, d*r)
		for i := range a {
			if rng.IntN(8) < trial%9 {
				a[i] = []int64{-1 << 63, -9, 1, 1, 1, 1<<63 - 1}[rng.IntN(6)]
			}
		}
		if trial%3 == 0 {
			copy(a[(r-1)*d:], a[:d])
		}
		check(a, d)
	}
}

func TestMergeBandFarPair(t *testing.T) {
	// The two rows have a joint pair beyond the width of the numeric
	// band. One also has an extra term to the left. Only full extension
	// can see this difference at the middle cut.
	const d = 1025
	e := []mergeEntry{{2, 0, 3}, {d - 1, 1, -2}, {2, 1, 3}, {0, 0, 1}, {d - 1, 0, -2}}
	small := 0
	p := mergeBandPrices(d, 2, 2, e, func(l, k, h, g int) {
		small++
		if g != 0 {
			t.Fatal("pair", l, k, h, g)
		}
	})
	if lo, hi := p.price(0, d/2, d); lo != 0 || hi != 1 || p.base != 2 || small != d-1 {
		t.Fatal(lo, hi, p.base, small)
	}
	if !mergeBandPriceFits(d, 2, 2, len(e)) ||
		mergeBandPriceFits(linearMax, 1, linearMax, 0) ||
		mergeBandPriceFits(1<<30, 1, 2, 0) ||
		mergeBandPriceFits(d, 1, d+1, 0) {
		t.Fatal("unchecked band product")
	}
}
