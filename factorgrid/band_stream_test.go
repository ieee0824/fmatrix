package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestBandStream(t *testing.T) {
	rng := rand.New(rand.NewPCG(276, 748))
	for n := 1; n <= 103; n += 2 {
		ids := rng.Perm(n)
		for i := 0; i < 37; i++ {
			ids = append(ids, rng.IntN(n))
		}
		rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		last := representatives(ids, n)
		labels := make([]place, len(ids))
		for i, t := range ids {
			j := t
			if last[t] != i {
				j = ^t
			}
			labels[i] = place{j, int64(rng.Uint64())}
		}
		for _, m := range []int{1, 3, 8} {
			x := make([]int64, len(ids)*m)
			for i := range x {
				x[i] = int64(rng.Uint64())
			}
			got, want := slices.Clone(x), slices.Clone(x)
			s := bandStream{data: x, width: m, groups: streamGroups(labels, n)}
			for col := range m {
				ref := make([]int64, n)
				for i, c := range labels {
					ref[c.index()] += c.scale * x[i*m+col]
				}
				s.data = x
				s.col = col
				s.pos = 0
				for _, val := range ref {
					if s.pull() != val {
						t.Fatal(n, col, "pull")
					}
				}
				if s.pos != len(ids) {
					t.Fatal("input copies")
				}
				s.data = got
				s.accumulate = col%2 == 0
				for j := n - 1; j >= 0; j-- {
					s.put(ref[j])
				}
				if s.pos != 0 {
					t.Fatal("output copies")
				}
				for i, c := range labels {
					val := ref[c.index()] * c.scale
					idx := i*m + col
					if s.accumulate {
						val += x[idx]
					}
					want[idx] = val
				}
			}
			if !slices.Equal(got, want) {
				t.Fatal(n, m)
			}
		}
	}
}
