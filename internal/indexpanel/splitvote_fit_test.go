//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Disjoint, cyclic column ranges. Neither dictionary needs to have
// a full-rank prefix. Every coordinate appears once as a row with the
// other dictionary zero, so the ordinary intersection recovers both.
func splitWorkload(g *rand.Rand, h, errors, sign int, dependent bool, start int) []int8 {
	var words [2][256]peelMask
	for side := range 2 {
		n := 256
		if side == 1 {
			n -= h
		}
		for j := range 64 {
			label := 1 + g.IntN(255)
			if j < 8 {
				label = 1 << j
			}
			if dependent && j < 15 {
				label = j%7 + 1
			}
			if j >= 56 {
				label = 1 << (j - 56)
			}
			col := (start + 64*side + j) & 127
			var choices []int
			for u := 0; u < n; u++ {
				b := bits.OnesCount(uint(u&label)) % 2
				if b == 1 {
					words[side][u].set(col)
				}
				if u > 0 && (sign == 0 || (sign == 1 && b == 0) || (sign == -1 && b == 1)) {
					choices = append(choices, u)
				}
			}
			g.Shuffle(len(choices), func(i, j int) { choices[i], choices[j] = choices[j], choices[i] })
			for _, u := range choices[:min(errors, len(choices))] {
				words[side][u][col>>5] ^= 1 << (col & 31)
			}
		}
	}
	const m = 1021
	a := make([]int8, 128*m)
	for i := range m {
		x, y := g.IntN(256), g.IntN(256-h)
		if i < 256 {
			x, y = i, 0
		} else if i < 511-h {
			x, y = 0, i-255
		}
		w := pairXor(words[0][x], words[1][y])
		for j := range 128 {
			a[128*i+j] = int8(w.bit(j))
		}
	}
	return a
}

func TestSplitVoteProducts(t *testing.T) {
	g := rand.New(rand.NewPCG(66, 2))
	for _, start := range []int{0, 16, 31, 95, 125} {
		for _, c := range []struct {
			h, e, sign        int
			dependent, expect bool
		}{
			{0, 0, 0, false, true}, {0, 4, 0, false, true}, {63, 4, 0, true, true},
			{15, 7, 0, true, true}, {0, 7, -1, true, true}, {0, 7, 1, true, true},
			{127, 0, 0, true, true}, {0, 28, 0, false, false},
		} {
			a := splitWorkload(g, c.h, c.e, c.sign, c.dependent, start)
			before := slices.Clone(a)
			var ref []byte
			for _, v := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
				p, e := PackSplitVote(a, 1021, 128, start, v[0], v[1])
				if e != nil || p.Transformed() != c.expect || !slices.Equal(a, before) {
					t.Fatal("bad fit", start, c, v, e, p.Transformed())
				}
				if !v[0] && !v[1] {
					ref = slices.Clone(p.data)
				} else if !slices.Equal(p.data, ref) {
					t.Fatal("plan changed", start, c, v)
				}
				checkFittedProduct(t, a, 128, p)
			}
		}
	}
}

func TestSplitVoteCopiesAndSignOverflow(t *testing.T) {
	for _, sign := range []int{-1, 0, 1} {
		z := make([]peelMask, 256)
		for j := range 128 {
			axis := j % 8
			for u := range 256 {
				if u&(1<<axis) != 0 {
					z[u].set(j)
				}
			}
			if sign == 0 {
				// Erase all non-address bits of rows 1 and 2. The three
				// words at 0, 1 and 2 now map to a single address.
				if j >= 8 {
					for _, u := range []int{1, 2} {
						z[u][j>>5] &^= 1 << (j & 31)
					}
				}
			} else {
				// Spread seven changes over 128 words of the requested sign.
				for i := range 7 {
					y := (7*(j/8) + i + 1) & 127
					u := (y & ((1 << axis) - 1)) | ((y >> axis) << (axis + 1))
					if sign < 0 {
						u |= 1 << axis
					}
					z[u][j>>5] ^= 1 << (j & 31)
				}
			}
		}
		var q splitPart
		if !q.fit(z, 128, 0, true, true) {
			t.Fatal("rejected", sign)
		}
		if sign == 0 {
			if q.ndups != 2 || q.plus != 2 || q.minus != 0 {
				t.Fatal("copies", q.ndups, q.plus, q.minus)
			}
		} else if (sign > 0 && q.plus <= 256) || (sign < 0 && q.minus <= 256) {
			t.Fatal("undersized test", sign, q.plus, q.minus)
		}
		src := make([]byte, q.size()+2)
		src[0], src[len(src)-1] = 88, 77
		q.encodeTerms(src[1:len(src)-1], z)
		w := make([]uint32, 512)
		b := make([]int8, 512)
		for turn := range 3 {
			for i := range b {
				b[i] = int8(i*93 + turn*171)
				if turn == 1 {
					b[i] = -128
				}
				if turn == 2 {
					b[i] = 127
				}
				w[i] = 0x89abcdef
			}
			if len(mendTable(w, b, src[1:len(src)-1], false)) != 0 || src[0] != 88 || src[len(src)-1] != 77 {
				t.Fatal("encoded counts")
			}
			for i, u := range z {
				v := roundEntry(w, int(q.keys[i]))
				for lane := range 4 {
					want := 0
					for j := range 128 {
						if u.bit(j) != 0 {
							want += int(b[4*j+lane])
						}
					}
					if want != int(int16(v>>(16*lane))) {
						t.Fatal(sign, turn, i, lane, want)
					}
				}
			}
		}
	}
}

func TestSplitVoteShortcuts(t *testing.T) {
	g := rand.New(rand.NewPCG(66, 3))
	for k := 8; k <= 128; k += 8 {
		for turn := range 16 {
			terms, truth := pairFixture(g, k, g.IntN(k), turn%8)
			var part splitPart
			d := part.book.init(&truth)
			labels := pairLabels{basis: truth}
			for _, x := range terms {
				guess := byte(g.Uint32())
				u, a := part.book.closest(x, guess, d)
				v, b := part.near(x, &labels, guess, d)
				if u != v || a != b {
					t.Fatal("tie change", k, guess, d)
				}
			}
		}
		a := make([]int8, k*871)
		for i := range a {
			a[i] = int8(g.Uint32() & 1)
		}
		for _, s := range []int{0, k - 1} {
			p, e := PackSplitVote(a, 871, k, s, true, true)
			if e != nil {
				t.Fatal("fallback", k, e)
			}
			checkFittedProduct(t, a, k, p)
		}
		a[0] = -2
		for _, s := range []int{0, -1, k} {
			if _, e := PackSplitVote(a, 871, k, s, true, true); e != ErrShape {
				t.Fatal("invalid", s)
			}
		}
	}
}
