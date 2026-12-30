//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPairVoteNearest(t *testing.T) {
	g := rand.New(rand.NewPCG(65, 2))
	for _, k := range []int{8, 16, 40, 64, 120, 128} {
		for turn := range 18 {
			first := g.IntN(k)
			terms, truth := pairFixture(g, k, first, turn%5)
			var b pairBook
			d := b.init(&truth)
			if d < 1 {
				t.Fatal(k, d)
			}
			var words [256]peelMask
			for u := range 256 {
				for i, v := range truth {
					if u&(1<<i) != 0 {
						for j, x := range v {
							words[u][j] ^= x
						}
					}
				}
				if b.word(byte(u)) != words[u] {
					t.Fatal("book", k, u)
				}
			}
			var p pairLabels
			if !p.vote(terms, k, first, 73) || p.basis != truth {
				t.Fatal("vote", k, first)
			}
			for row, x := range terms {
				guess := p.guess[row]
				best := guess
				r := pairXor(x, words[guess])
				for i, y := range words {
					v := pairXor(x, y)
					if v.width() < r.width() {
						r, best = v, byte(i)
					}
				}
				u, s := b.closest(x, guess, d)
				if best != u || s != r {
					t.Fatal("nearest", k, d, row, best, u)
				}
			}
			var m mendPart
			ok := m.fitPair(terms, k, &p)
			if !ok && k*(turn%5) <= 256 {
				t.Fatal("false overflow", k, turn)
			}
			if ok {
				if m.nextra+m.ndown > k*(turn%5) {
					t.Fatal("excess cost", k, turn)
				}
				checkFittedPart(t, terms, k, &m)
			}
		}
	}
}

func TestPairVoteDuplicateAndCapacity(t *testing.T) {
	// Each address bit appears in three columns. Two rows with
	// different errors decode to the same word.
	var p pairLabels
	for i := range 8 {
		p.basis[i].set(i)
		p.basis[i].set(i + 8)
		p.basis[i].set(i + 16)
	}
	var book pairBook
	if book.init(&p.basis) != 3 {
		t.Fatal("minimum distance")
	}
	terms := make([]peelMask, 256)
	for i := range terms {
		terms[i] = book.word(byte(i >> 1))
		if i%2 == 0 {
			terms[i][0] ^= 1 << 0
		} else {
			terms[i][0] ^= 1 << 9
		}
		p.guess[i] = byte(terms[i][0])
	}
	var m mendPart
	if !m.fitPair(terms, 24, &p) || m.ndups != 128 || m.nextra != 128 || m.ndown != 128 {
		t.Fatal("copies", m.ndups, m.nextra, m.ndown)
	}
	checkFittedPart(t, terms, 24, &m)
	for _, drop := range []bool{false, true} {
		var q pairLabels
		for i := range 8 {
			q.basis[i].set(i)
		}
		for j := 8; j < 128; j++ {
			q.basis[0].set(j)
		}
		var b pairBook
		b.init(&q.basis)
		v := byte(0)
		if drop {
			v = 1
		}
		for i := range 256 {
			terms[i] = b.word(v)
			terms[i][0] ^= 1 << 10
			q.guess[i] = v
		}
		var full, overflow mendPart
		if !full.fitPair(terms, 128, &q) || full.nextra+full.ndown != 256 {
			t.Fatal("exact capacity", drop)
		}
		checkFittedPart(t, terms, 128, &full)
		terms[1][0] ^= 1 << 9
		if overflow.fitPair(terms, 128, &q) {
			t.Fatal("overrun", drop)
		}
	}
}

func pairMatrix(m, start int, g *rand.Rand, noise int) []int8 {
	a := make([]int8, 128*m)
	var address [256]int
	var used [256]bool
	for i := range 256 {
		address[i] = i
	}
	// Disjoint transpositions along the edges of the address
	// cube. Leave the zero row intact for both dictionaries.
	used[0] = true
	for j := range 8 {
		for range min(2, noise/2) {
			for u := range 256 {
				v := u ^ (1 << j)
				if used[u] || used[v] {
					continue
				}
				used[u], used[v] = true, true
				address[u], address[v] = v, u
				break
			}
		}
	}
	for i := range m {
		x, y := g.IntN(256), g.IntN(256)
		if i < 256 {
			x, y = i, 0
		} else if i < 511 {
			x, y = 0, i-255
		}
		for side, u := range []int{x, y} {
			for j := range 64 {
				label := (j*13 + 71 + side*18) & 255
				v := bits.OnesCount(uint(u&label)) & 1
				if j < 8 {
					v = (address[u] >> j) & 1
				} else if u > 0 && (u+29*j+side*13)%255 < noise {
					v ^= 1
				}
				a[128*i+(start+64*side+j)%128] = int8(v)
			}
		}
	}
	return a
}

func TestPairVoteProducts(t *testing.T) {
	g := rand.New(rand.NewPCG(65, 3))
	for _, s := range []int{0, 16, 29, 63, 127} {
		for _, noise := range []int{0, 2, 4, 38} {
			a := pairMatrix(1021, s, g, noise)
			clone := slices.Clone(a)
			for _, greedy := range []bool{false, true} {
				for _, limit := range []int{1, 7, 73, 127} {
					p, e := PackPairVote(a, 1021, 128, s, limit, greedy)
					if e != nil || !slices.Equal(clone, a) {
						t.Fatal("pack", s, noise, e)
					}
					if limit >= 73 && p.Transformed() != (noise < 38) {
						t.Fatal("admission", s, noise, limit, greedy, p.Transformed())
					}
					checkFittedProduct(t, a, 128, p)
				}
			}
		}
	}
	for _, v := range []struct{ start, limit int }{{-1, 7}, {128, 7}, {0, 128}, {0, 0}, {0, 2}} {
		if _, e := PackPairVote(make([]int8, 128), 1, 128, v.start, v.limit, true); e != ErrShape {
			t.Fatal("arguments", v)
		}
	}
	for _, k := range []int{8, 32, 56, 104, 128} {
		a := make([]int8, 217*k)
		for i := range a {
			a[i] = int8(g.Uint32() & 1)
		}
		for _, s := range []int{0, k - 1} {
			p, e := PackPairVote(a, 217, k, s, 7, true)
			if e != nil {
				t.Fatal(k, s, e)
			}
			checkFittedProduct(t, a, k, p)
		}
	}
}
