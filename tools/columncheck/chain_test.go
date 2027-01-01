package main

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestChainBounds(t *testing.T) {
	rng := rand.New(rand.NewPCG(101742, 22356))
	for _, k := range lengths {
		for m := 1; m <= 8; m++ {
			for low := 0; low <= 3; low++ {
				c := newChain(k, m, low)
				high := c.high()
				x := make([]int, c.size())
				for it := range 100 {
					for j := range x {
						x[j] = rng.IntN(2*k+1) - k
						if it < 2 {
							x[j] = k * (1 - 2*it)
						}
					}
					z := c.encode(x)
					if it == 0 {
						limit := c.cost()
						limit.Mul(limit, num(k))
						for _, v := range z {
							if v.Cmp(limit) != 0 {
								t.Fatal(c, v, limit)
							}
						}
					}
					if y := c.decode(z); !slices.Equal(x, y) {
						t.Fatal(c, x, y)
					}
					elevated := high.encode(x)
					if y := high.decode(elevated); !slices.Equal(x, y) {
						t.Fatal(high, x, y)
					}
					if it == 0 {
						peak := num(0)
						for _, v := range elevated {
							if peak.Cmp(v) < 0 {
								peak.Set(v)
							}
						}
						if peak.Cmp(high.cost().Mul(high.cost(), num(k))) != 0 {
							t.Fatal(c, peak)
						}
					}
				}
			}
		}
	}
}

// n=(t+1)m+1 and Q=b^m attain the counting bound even after
// appending t private high digits. Include large widths where the
// sums do not fit a fixed-size integer.
func TestChainPerfectPowers(t *testing.T) {
	for m := 1; m <= 8; m++ {
		for _, b := range []int{3, 5, 7} {
			q := 1
			for range m {
				q *= b
			}
			k := (q - 1) / 2
			for extra := range 4 {
				c := newChain(k, m, extra)
				p := c.high()
				bound := plan{k: k, n: c.size(), m: m, q: c.q}
				if p.cost().Cmp(bound.lower()) != 0 {
					t.Fatal(q, m, extra, p.cost(), bound.lower())
				}
				x := make([]int, p.size())
				for i := range x {
					x[i] = k * (1 - 2*(i%2))
				}
				if y := p.decode(p.encode(x)); !slices.Equal(x, y) {
					t.Fatal(q, m, x, y)
				}
			}
		}
	}
}

// Enumerate every row up to reversal of the sign, including zeros
// in arbitrary positions. The all-zero row adds no information.
func signedRows(n, limit int, box bool) [][]int {
	var out [][]int
	a := make([]int, n)
	var walk func(int, int, bool)
	walk = func(i, left int, nonzero bool) {
		if i == n {
			if nonzero {
				out = append(out, slices.Clone(a))
			}
			return
		}
		start := 0
		if nonzero {
			start = -left
		}
		for x := start; x <= left; x++ {
			a[i] = x
			next := left
			if !box {
				next -= max(x, -x)
			}
			walk(i+1, next, nonzero || x != 0)
		}
	}
	walk(0, limit, false)
	return out
}

// Independent finite check, using no minors and no chain decoding.
// Each bit denotes an actual possible difference of two answers.
// A matrix fails to distinguish them iff all m rows keep the bit.
func TestSmallImpossibleMatrices(t *testing.T) {
	for _, c := range [][2]int{{1, 4}, {2, 1}, {2, 2}, {2, 5}, {2, 8}, {3, 1}, {3, 4}, {4, 1}} {
		m, k := c[0], c[1]
		price := int(newChain(k, m, 0).cost().Int64()) - 1
		rows := signedRows(m+1, price, false)
		diff := signedRows(m+1, 2*k, true)
		count := 0
		masks := make([][]uint64, len(rows))
		words := (len(diff) + 63) / 64
		for i, r := range rows {
			mask := make([]uint64, words)
			for j, d := range diff {
				dot := 0
				for h, x := range r {
					dot += x * d[h]
				}
				if dot == 0 {
					mask[j/64] |= 1 << (j % 64)
				}
			}
			masks[i] = mask
		}
		var enumerate func(int, int)
		choice := make([]int, m)
		enumerate = func(pos, start int) {
			if pos < m {
				for i := start; i <= len(rows)-m+pos; i++ {
					choice[pos] = i
					enumerate(pos+1, i+1)
				}
				return
			}
			count++
			for i := range words {
				w := ^uint64(0)
				for _, r := range choice {
					w &= masks[r][i]
				}
				if w != 0 {
					return
				}
			}
			t.Fatal("missing collision", m, k, choice)
		}
		enumerate(0, 0)
		if count == 0 {
			t.Fatal(m, k)
		}
		t.Logf("K %d, m %d, maximum cost %d: %d matrices, %d difference vectors", k, m, price, count, len(diff))
	}
}
