//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"testing"
)

func TestPairVoteBitCounts(t *testing.T) {
	g := rand.New(rand.NewPCG(65, 0))
	var c pairCounts
	var counter [128]int
	for n := 1; n <= 127; n++ {
		x, y := peelMask{g.Uint32(), g.Uint32(), g.Uint32(), ^uint32(0)}, peelMask{g.Uint32(), g.Uint32(), g.Uint32(), 0}
		c.add(x, y)
		for j := range 128 {
			counter[j] += int(x.bit(j) ^ y.bit(j))
		}
		for k := 0; k < 128; k++ {
			got := c.atLeast(k)
			for j, v := range counter {
				if (got.bit(j) != 0) != (v >= k) {
					t.Fatal(n, k, j, v)
				}
			}
		}
	}
}

func pairFixture(g *rand.Rand, k, start, errors int) ([]peelMask, [8]peelMask) {
	var truth [8]peelMask
	rows := make([]peelMask, 256)
	for j := range k {
		label := g.IntN(256)
		if j < 8 {
			label = 1 << j
		}
		col := (start + j) % k
		for i := range 8 {
			if label&(1<<i) == 0 {
				continue
			}
			truth[i].set(col)
			for u := range 256 {
				if u&(1<<i) != 0 {
					rows[u][col>>5] ^= 1 << (col & 31)
				}
			}
		}
		for _, u := range g.Perm(256)[:errors] {
			rows[u][col>>5] ^= 1 << (col & 31)
		}
	}
	g.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
	return rows, truth
}

func TestPairVoteFullDictionary(t *testing.T) {
	g := rand.New(rand.NewPCG(65, 1))
	for _, k := range []int{8, 16, 24, 56, 88, 128} {
		for start := range k {
			for errors := 0; errors <= 4; errors++ {
				rows, truth := pairFixture(g, k, start, errors)
				var p pairLabels
				if !p.vote(rows, k, start, 18*errors+1) || p.basis != truth {
					t.Fatal("lost label", k, start, errors)
				}
			}
		}
	}
}

func TestPairVoteBounds(t *testing.T) {
	var p pairLabels
	z := make([]peelMask, 256)
	for _, q := range []struct{ n, k, start, t int }{{256, 128, 0, 73}, {2, 128, 0, 73}, {256, 0, 0, 1}, {256, 128, 128, 73}, {256, 128, 0, 0}, {256, 128, 0, 128}, {256, 128, 0, 4}} {
		if p.vote(z[:q.n], q.k, q.start, q.t) {
			t.Fatal("invalid or missing pairs", q)
		}
	}
}
