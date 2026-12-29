//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func assertAffine(t *testing.T, rows, truth []peelMask, k, start, r, h, insert int) {
	t.Helper()
	before := slices.Clone(rows)
	want := make(map[peelMask]bool, len(truth))
	d := 129
	for _, x := range truth {
		want[x] = true
		if x != truth[0] {
			d = min(d, pairXor(x, truth[0]).width())
		}
	}
	if len(want) != 1<<r {
		t.Fatal("ground truth rank")
	}
	for _, fast := range []bool{false, true} {
		var labels pairLabels
		var book pairBook
		for rank := min(k, 8); rank >= r; rank-- {
			off, dist, ok := labels.fitAffine(rows, k, start, rank, h, insert, fast, &book)
			if !ok && rank > r {
				continue
			}
			if !ok || rank != r || dist != d {
				t.Fatal("rank or distance", r, k, len(rows), h, insert, start, fast, rank, dist, d)
			}
			for u := range 1 << r {
				if !want[pairXor(off, book.word(byte(u)))] {
					t.Fatal("wrong point", r, h, start, fast, u)
				}
			}
		}
	}
	if !slices.Equal(before, rows) {
		t.Fatal("changed observations")
	}
}

func TestAffineSpans(t *testing.T) {
	g := rand.New(rand.NewPCG(68, 1))
	word := func(k int) (x peelMask) {
		for j := range k {
			if g.Uint32()&1 != 0 {
				x.set(j)
			}
		}
		return x
	}
	for r := 1; r <= 8; r++ {
		m := 1 << (r - 1)
		for scenario := range 256 {
			k := 8 * (1 + g.IntN(16))
			h := g.IntN(m)
			u := g.IntN(min(m-h-1, 256-2*m+h) + 1)
			dup := g.IntN(1 + min(m, 256-(2*m-h+u)))
			rows := make([]peelMask, 0, 2*m-h+u+dup)
			var basis [8]peelMask
			offset := word(k)
			for j := range k {
				c := g.IntN(1 << r)
				if j >= k-r {
					c = 1 << (j - k + r)
				} else if scenario%3 == 0 {
					c &= 7
				}
				for i := range r {
					if c>>i&1 != 0 {
						basis[i].set(j)
					}
				}
			}
			truth := []peelMask{offset}
			for _, x := range basis[:r] {
				for _, w := range truth {
					truth = append(truth, pairXor(w, x))
				}
			}
			for _, i := range g.Perm(2 * m)[:2*m-h] {
				rows = append(rows, truth[i])
			}
			for range dup {
				rows = append(rows, rows[g.IntN(len(rows))])
			}
			s := (m - h - u - 1) / 2
			bad := g.IntN(s + 1)
			left := s - bad
			var caps [128]int
			if scenario%2 == 0 {
				for j := range k {
					caps[j] = left / r
				}
				for _, j := range g.Perm(k)[:left%r] {
					caps[j]++
				}
			} else {
				for range left {
					caps[g.IntN(k)]++
				}
			}
			for _, i := range g.Perm(len(rows))[:bad] {
				rows[i] = word(k)
			}
			for j, c := range caps[:k] {
				if c == 0 {
					continue
				}
				for _, i := range g.Perm(len(rows))[:c] {
					rows[i][j>>5] ^= 1 << (j & 31)
				}
			}
			for range u {
				rows = append(rows, word(k))
			}
			g.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
			limit := u
			if dup == 0 && scenario%5 == 0 {
				limit = 256
			}
			assertAffine(t, rows, truth, k, g.IntN(k), r, h, limit)
		}
	}
}

// The last column is one plus the parity of all eight coordinates.
// The first 70 equations for its constant are wrong. The largest
// eight column budgets sum to 63 and the ninth is 7.
func TestAffineNeedsMoreThan127Votes(t *testing.T) {
	var rows, truth []peelMask
	for u := range 256 {
		truth = append(truth, peelMask{uint32(u | ((1 ^ (bits.OnesCount(uint(u)) & 1)) << 8))})
	}
	rows = slices.Clone(truth)
	i := 0
	for j := range 9 {
		for range 8 - j/7 {
			rows[i][0] ^= 1 << j
			i++
		}
	}
	if i != 70 {
		t.Fatal("errors")
	}
	var p pairLabels
	var b pairBook
	z, _, ok := p.fitAffine(rows, 16, 0, 8, 0, 0, true, &b)
	if !ok || z != (peelMask{256}) || p.translation(rows, &b, 63).bit(8) != 0 {
		t.Fatal("majority", z)
	}
	for start := range 16 {
		assertAffine(t, rows, truth, 16, start, 8, 0, 0)
	}
}

func TestAffineInvalid(t *testing.T) {
	var p pairLabels
	var b pairBook
	for _, a := range []struct{ r, h, u, n int }{{1, 0, -1, 2}, {1, -1, 0, 2}, {1, 0, 0, 1}, {0, 0, 0, 0}, {8, 0, 0, 257}, {9, 0, 0, 256}, {8, 128, 0, 128}, {7, 2, 63, 192}, {8, 0, 0, 256}} {
		if _, _, ok := p.fitAffine(make([]peelMask, a.n), 16, 0, a.r, a.h, a.u, true, &b); ok {
			t.Fatal(a)
		}
	}
}

// Equality h + 2(b+S) + u = 20 + 2*(18+32) + 8 = 128.
// Both explanations must pay their row replacements separately;
// the inserted records count neither as originals nor as bit flips.
func TestAffineInsertionBoundary(t *testing.T) {
	type match struct{ l, r, y int }
	var pairs []match
	var spare []match
	for i := range 256 {
		if bits.OnesCount(uint(i))%2 == 0 {
			pairs = append(pairs, match{i, i, i})
		}
	}
	for direction, edges := range splitDirections(t) {
		n := 12
		if direction < 2 {
			n = 14
		}
		for i, x := range edges {
			l, r := x|256, (x^(1<<direction))|256
			y := l
			if i < n/2 {
				y = r
			}
			if i < n {
				pairs = append(pairs, match{l, r, y})
			} else {
				spare = append(spare, match{l, r, y})
			}
		}
	}
	for _, e := range spare[:8] {
		pairs = append(pairs, match{e.l, -1, e.l}, match{-1, e.r, e.r})
	}
	seen := map[int]bool{}
	for _, e := range pairs {
		seen[e.y] = true
	}
	if len(pairs) != 244 || len(seen) != 244 {
		t.Fatal("boundary observations")
	}
	for side := range 2 {
		var err [9]int
		originals := map[int]bool{}
		insert := 0
		for _, e := range pairs {
			x, mask := e.l, 511
			if side == 1 {
				x, mask = e.r, 255
			}
			if x == -1 {
				insert++
				continue
			}
			if bits.OnesCount(uint(x&mask))&1 != 0 {
				t.Fatal("original outside space")
			}
			originals[x] = true
			if x != e.y {
				v := uint(x ^ e.y)
				if bits.OnesCount(v) != 1 {
					t.Fatal("edge")
				}
				err[bits.TrailingZeros(v)]++
			}
		}
		bad := 0
		for _, n := range err {
			bad += max(0, n-4)
		}
		if insert != 8 || len(originals) != 236 || bad != 18 {
			t.Fatal(side, insert, len(originals), bad)
		}
	}
}

func TestAffineBelowInsertionBoundary(t *testing.T) {
	// Translate the parity space to its other coset, remove 20
	// points, repeat 11, replace 17, flip four bits in each of
	// nine columns and insert nine rows. The bound becomes 127.
	truth := make([]peelMask, 256)
	for i := range truth {
		truth[i][0] = uint32(i | ((1 ^ (bits.OnesCount(uint(i)) & 1)) << 8))
	}
	x := append(slices.Clone(truth[:236]), truth[:11]...)
	for i := range 17 {
		x[i][0] ^= 511
	}
	for j := range 9 {
		for b := range 4 {
			x[17+4*j+b][0] ^= 1 << j
		}
	}
	for i := range 9 {
		x = append(x, peelMask{uint32((177*i + 57) & 511)})
	}
	for start := range 16 {
		assertAffine(t, x, truth, 16, start, 8, 20, 9)
	}
}

func TestAffineOverlappingErrors(t *testing.T) {
	// All columns have 63 flips; every projection still sees only
	// 63 incorrect rows. The 8 largest marginal counts sum to 504.
	truth := make([]peelMask, 256)
	for i := range truth {
		truth[i] = peelMask{uint32(i | ((i ^ (i >> 1) ^ 137) << 8))}
	}
	x := slices.Clone(truth)
	for i := range 63 {
		x[i][0] ^= 0xffff
	}
	for start := range 16 {
		assertAffine(t, x, truth, 16, start, 8, 0, 0)
	}
}
