package corner

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestHistorySnapshots(t *testing.T) {
	rng := rand.New(rand.NewPCG(997, 481))
	for _, n := range []int{1, 2, 7, 97} {
		owners := make([]int, 4096)
		for i := range owners {
			owners[i] = rng.IntN(n)
		}
		builder := newBuilder(n, owners)
		var want []int
		type snapshot struct {
			at    uint32
			head  int
			items []int
		}
		var snapshots []snapshot
		for i, owner := range owners {
			// Several edits may share a version.
			v := uint32(i/3 + 1)
			builder.insert(i, v)
			want = slices.DeleteFunc(want, func(k int) bool { return owners[k] == owner })
			want = slices.Insert(want, 0, i)
			if i%4 == 1 {
				item := want[rng.IntN(len(want))]
				builder.removeItem(item, v)
				want = slices.DeleteFunc(want, func(k int) bool { return k == item })
			}
			if i > n {
				item := i - n
				builder.removeItem(item, v)
				want = slices.DeleteFunc(want, func(k int) bool { return k == item })
			}
			if i%3 == 2 {
				snapshots = append(snapshots, snapshot{v, builder.head, slices.Clone(want)})
			}
		}
		if len(builder.nodes) > 1+2*len(owners) {
			t.Fatal("too many copies")
		}
		for _, s := range snapshots {
			idx := s.head
			for j, item := range s.items {
				if idx == 0 || builder.nodes[idx].item != item {
					t.Fatal("bad snapshot", n, s.at, j, idx, item)
				}
				idx = builder.nodes[idx].then(s.at)
			}
			if idx != 0 {
				t.Fatal("unexpected tail")
			}
		}
	}
}
