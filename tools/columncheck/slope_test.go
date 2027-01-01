package main

import (
	"math/big"
	"math/rand/v2"
	"testing"
)

func TestSlopeStructure(t *testing.T) {
	samples, checked := 0, 0
	for m := 3; m <= 8; m++ {
		for _, e := range slopeGrid {
			s := slopeSample(m, e)
			samples++
			n := lzeros(m + 1)
			for i := range n {
				n[i] = ltimes(power(s.p, i), power(s.q, m-i))
			}
			for i := range n {
				c := ltimes(power(s.a, i), power(s.b, m-i))
				if ldot(s.d[i], n).Cmp(c) != 0 {
					t.Fatal("normalized column", m, e, i)
				}
				if s.d[i][i].Cmp(s.width) < 0 {
					t.Fatal("diagonal", m, e, i)
				}
				for j, h := range s.h {
					u := lminus(ltimes(s.a, s.d[j][i]), ltimes(s.b, s.d[j+1][i]))
					v := num(0)
					if i < m {
						v.Add(v, ltimes(s.p, h[i]))
					}
					if i > 0 {
						v.Sub(v, ltimes(s.q, h[i-1]))
					}
					if u.Cmp(v) != 0 {
						t.Fatal("linked identity", m, e, i, j)
					}
				}
			}
			// Tiny sign patterns are the only possible collisions
			// after the dominance check. Exhaust them for the two
			// endpoints of the grid, without using the sign argument.
			if e != slopeGrid[0] && e != slopeGrid[len(slopeGrid)-1] {
				continue
			}
			var enumerate func(int, bool)
			sum := lzeros(m + 1)
			enumerate = func(col int, any bool) {
				if col == m+1 {
					if !any {
						return
					}
					checked++
					for _, y := range sum {
						if new(big.Int).Abs(y).Cmp(s.width) >= 0 {
							return
						}
					}
					t.Fatal("short image", m, e, sum)
				}
				enumerate(col+1, any)
				for i := range sum {
					sum[i].Add(sum[i], s.d[i][col])
				}
				enumerate(col+1, true)
				for i := range sum {
					sum[i].Sub(sum[i], s.d[i][col])
				}
				if !any {
					return
				} // First nonzero coordinate is positive.
				for i := range sum {
					sum[i].Sub(sum[i], s.d[i][col])
				}
				enumerate(col+1, true)
				for i := range sum {
					sum[i].Add(sum[i], s.d[i][col])
				}
			}
			enumerate(0, false)
		}
	}
	t.Log("widths", samples, "signed directions", checked)
}

func TestSlopeRead(t *testing.T) {
	rng := rand.New(rand.NewPCG(207, 331))
	samples, probes, most := 0, 0, 0
	for m := 3; m <= 8; m++ {
		for _, e := range slopeGrid {
			s := slopeSample(m, e)
			k := lquo(lminus(s.width, num(1)), num(2))
			for tcase := range 16 {
				x := lzeros(2*m + 1)
				for i := range x {
					switch tcase {
					case 0:
						x[i].Set(k)
					case 1:
						x[i].Neg(k)
					case 2:
						if i%2 == 1 {
							x[i].Set(k)
						} else {
							x[i].Neg(k)
						}
					case 3: // zero
					default:
						for b := 0; b < s.width.BitLen(); b += 64 {
							x[i].Lsh(x[i], 64)
							x[i].Add(x[i], new(big.Int).SetUint64(rng.Uint64()))
						}
						x[i].Mod(x[i], s.width)
						x[i].Sub(x[i], k)
					}
				}
				y, numTrials := s.decode(s.encode(x))
				for i, v := range x {
					if v.Cmp(y[i]) != 0 {
						t.Fatal(m, e, tcase, i, v, y[i])
					}
				}
				samples++
				probes += numTrials
				most = max(most, numTrials)
			}
		}
	}
	t.Log("box tests", samples, "candidates", probes, "maximum", most)
}
