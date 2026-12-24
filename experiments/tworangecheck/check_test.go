// An independent check of the two-range recurrence. These tests deliberately
// import neither the production selector nor the multiplication kernels.
package tworangecheck

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Rows in this oracle have at most 64 slots. Mask bits mark occupied slots.
func span(lo, hi int) uint64 { return (uint64(1)<<(hi-lo) - 1) << lo }

// Objective pair, number of intervals, total length, first start, first
// length, second start, exceptions. The last field is redundant for ties.
type key [8]int

func less(a, b key) bool { return slices.Compare(a[:], b[:]) < 0 }

// Enumerate every feasible ordered pair, counting exceptions outside the
// union directly. Keep a separate answer limited to at most one interval.
func enumerate(width, step int, mask uint64, bytesFirst bool) (key, key) {
	end := (width + 7) &^ 7
	best, old := key{1 << 20}, key{1 << 20}
	visit := func(a, b, c, d int) {
		e := bits.OnesCount64(mask &^ (span(a, b) | span(c, d)))
		length := b - a + d - c
		size, work := 2*length+4*e, 54*(length/8)
		for n := e; n > 0; {
			if n >= 4 {
				work += 38
				n -= 4
			} else {
				work += 11
				n--
			}
		}
		n := 0
		if b > a {
			n++
			if e > 0 {
				size += 4
				work += 12
			}
		}
		if d > c {
			n++
			size += 4
			work += 10
		}
		k := key{work, size, n, length, a, b - a, c, e}
		if bytesFirst {
			k[0], k[1] = k[1], k[0]
		}
		if less(k, best) {
			best = k
		}
		if n < 2 && less(k, old) {
			old = k
		}
	}
	visit(0, 0, 0, 0)
	for a := 0; a+8 <= end; a += step {
		for b := a + 8; b <= end; b += 8 {
			visit(a, b, 0, 0)
			for c := b; c+8 <= end; c += step {
				for d := c + 8; d <= end; d += 8 {
					visit(a, b, c, d)
				}
			}
		}
	}
	return best, old
}

type path struct{ count, start, length, second, length2, outside int }

// An open interval stores minus its start as its provisional length.
// Arithmetic shift divides by eight rounding down, including negative
// lengths. Closing at a common end adds the same amount in each class.
func (p path) rank(bytesFirst bool) key {
	d, e := (p.length+p.length2)>>3, p.outside
	j, k := 0, 0
	if p.count > 0 && e > 0 {
		j = 1
	}
	if p.count == 2 {
		k = 1
	}
	b := 16*d + 4*(e+j+k)
	t := 54*d + 38*(e/4) + 11*(e%4) + 12*j + 10*k
	if bytesFirst {
		t, b = b, t
	}
	return key{t, b, p.count, p.length + p.length2, p.start, p.length, p.second, e}
}

// Zero exceptions have their own class because they avoid the mixed charge.
type frontier [5]path

func (f *frontier) retain(p path, bytesFirst bool) {
	i := 0
	if p.outside > 0 {
		i = 1 + p.outside%4
	}
	if q := f[i]; q.count == 0 || less(p.rank(bytesFirst), q.rank(bytesFirst)) {
		f[i] = p
	}
}

// A second formulation tracks exceptions already passed, including the
// suffix since the last interval. It never needs a final full-cover repair.
func scan(width, step int, mask uint64, bytesFirst, skip bool) key {
	var finished [2]frontier
	var open [2][8]frontier
	previous, end := 0, (width+7)&^7
	for x := 0; x <= end; x += step {
		if skip && x >= 8 && x+8 <= end {
			window := span(x-8, x+8)
			if mask&window == 0 || mask&window == window {
				continue
			}
		}
		before := bits.OnesCount64(mask & span(0, x))
		for i := range finished {
			if before > previous {
				var advanced frontier
				for _, p := range finished[i] {
					if p.count != 0 {
						p.outside += before - previous
						advanced.retain(p, bytesFirst)
					}
				}
				finished[i] = advanced
			}
			for _, p := range open[i][x%8] {
				if p.count != 0 {
					if i == 0 {
						p.length += x
					} else {
						p.length2 += x
					}
					finished[i].retain(p, bytesFirst)
				}
			}
		}
		open[0][x%8].retain(path{1, x, -x, 0, 0, before}, bytesFirst)
		for _, p := range finished[0] {
			if p.count != 0 {
				p.count, p.second, p.length2 = 2, x, -x
				open[1][x%8].retain(p, bytesFirst)
			}
		}
		previous = before
	}
	best := path{outside: previous}.rank(bytesFirst)
	for _, f := range finished {
		for _, p := range f {
			if p.count != 0 && less(p.rank(bytesFirst), best) {
				best = p.rank(bytesFirst)
			}
		}
	}
	return best
}

func check(t *testing.T, width int, mask uint64) {
	t.Helper()
	for _, step := range []int{1, 2} {
		for _, bytesFirst := range []bool{false, true} {
			best, old := enumerate(width, step, mask, bytesFirst)
			checkImplementation(t, width, step, mask, bytesFirst, best, old)
			for _, skip := range []bool{false, true} {
				got := scan(width, step, mask, bytesFirst, skip)
				if got != best || less(old, got) {
					t.Fatalf("width=%d step=%d mask=%#x bytesFirst=%t skip=%t got=%v want=%v old=%v",
						width, step, mask, bytesFirst, skip, got, best, old)
				}
			}
		}
	}
}

func TestEveryMaskThrough16(t *testing.T) {
	for width := 1; width <= 16; width++ {
		for mask := uint64(0); mask < 1<<width; mask++ {
			check(t, width, mask)
		}
	}
}

// Widths through 16 only permit touching intervals. Vary both outer
// eight-slot blocks independently, with eight empty slots between them.
func TestTwoIslands(t *testing.T) {
	for left := range uint64(256) {
		for right := range uint64(256) {
			check(t, 24, left|right<<16)
		}
	}
}

func TestSeparated(t *testing.T) {
	everyThird := span(0, 8) | span(16, 48)
	for i := 18; i < 40; i += 3 {
		everyThird &^= 1 << i
	}
	for _, tc := range []struct {
		width      int
		mask       uint64
		bytesFirst bool
		best, old  key
	}{
		{24, span(0, 8) | span(16, 24), false,
			key{118, 36, 2, 16, 0, 8, 16, 0}, key{142, 52, 1, 8, 0, 8, 0, 8}},
		{32, span(2, 10) | span(22, 30) | 1 | 1<<13 | 1<<18 | 1<<31, false,
			key{168, 56, 2, 16, 2, 8, 22, 4}, key{180, 68, 1, 8, 2, 8, 0, 12}},
		{24, span(0, 5) | span(16, 21), true,
			key{36, 118, 2, 16, 0, 8, 13, 0}, key{40, 98, 0, 0, 0, 0, 0, 10}},
		{48, span(0, 16) | 0x2aaa0000 | span(32, 48), false,
			key{309, 100, 2, 32, 0, 16, 32, 7}, key{324, 96, 1, 48, 0, 48, 0, 0}},
		// A provisional charge for mixing would hide the full cover in
		// the same residue class as the solution with 4 or 16 exceptions.
		{32, span(0, 8) | span(16, 20) | span(24, 32), true,
			key{52, 172, 2, 24, 0, 8, 16, 0}, key{64, 216, 1, 32, 0, 32, 0, 0}},
		{48, everyThird, false,
			key{280, 84, 2, 40, 0, 8, 16, 0}, key{294, 116, 1, 8, 0, 8, 0, 24}},
	} {
		check(t, tc.width, tc.mask)
		if b, o := enumerate(tc.width, 1, tc.mask, tc.bytesFirst); b != tc.best || o != tc.old {
			t.Fatalf("width=%d mask=%#x best=%v old=%v", tc.width, tc.mask, b, o)
		}
	}
}

func TestLongerRows(t *testing.T) {
	rng := rand.New(rand.NewPCG(53029, 69763))
	for i := range 1024 {
		width := 17 + rng.IntN(48)
		mask := rng.Uint64() & span(0, width)
		lo := rng.IntN(width - 15)
		hi := lo + 16 + rng.IntN(width-lo-15)
		switch i % 4 {
		case 1:
			mask |= span(lo, hi)
		case 2:
			mask &^= span(lo, hi)
		case 3:
			mask = span(0, lo) | span(hi, width)
		}
		check(t, width, mask)
	}
}
