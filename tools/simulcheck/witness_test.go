package main

import (
	"math/rand/v2"
	"testing"
)

func TestWitnessCap(t *testing.T) {
	rng := rand.New(rand.NewPCG(62, 9876))
	for _, k := range []int{1, 63, 64, 65, 127, 129, 511, 1024, 1152} {
		r := drawRows(rectCase{"cap", 5, k, 7, uint64(k)})
		m := r.supports()
		for j, right := range r.b {
			for row := range r.m {
				for col := range r.n {
					x, common := 0, 0
					for i, a := range r.a[row*k:][:k] {
						v := int(a * right[i*r.n+col])
						x += v
						common += oddAbs(v)
					}
					if common != m.common(j, row, col) || x != m.direct(j, row, col) || x != int(r.want[j][row*r.n+col]) {
						t.Fatal(k, j, row, col)
					}
					for _, goal := range []int{-1, common - 1, common, common + 1, rng.IntN(k + 1)} {
						var st supportStats
						v := m.trim(j, row, col, goal, &st)
						if v < common || v > m.bound(j, row, col) || (v <= goal) != (common <= goal) || st.words > m.words {
							t.Fatal(v, common, goal, st)
						}
					}
				}
			}
		}
	}
}

func TestSingleCarryAggregate(t *testing.T) {
	for _, k := range []int{512, 768, 1024, 1152} {
		for _, room := range []bool{true, false} {
			b, m, g := peakChoice(k, room)
			n := 1
			for size := 1; size <= g; size++ {
				n *= m
				pk := carryPacket{0, size, b, m, n, checkCoefficient(n, m, b, true)}
				p := pk.b*pk.u + 1
				for a := -n + 1; a < n; a++ {
					for _, c := range []int{-n / m, -1, 0, 1, n / m} {
						x, y, both := pk.totals(pk.b*c - p*a)
						if both || x != a || y != c {
							t.Fatal(pk, a, c, x, y, both)
						}
					}
				}
			}
		}
	}
}
