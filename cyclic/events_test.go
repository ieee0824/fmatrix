package cyclic

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func TestRankedEvents(t *testing.T) {
	if unsafe.Sizeof(RunEvent{}) != 16 {
		t.Fatal("event representation")
	}
	rng := rand.New(rand.NewPCG(888, 176))
	for i := range 3500 {
		v := make([]RunEvent, rng.IntN(97))
		var want int64
		for j := range v {
			k := rng.Uint32N(16)
			if i&1 == 0 {
				k = math.MaxUint32 - k
			}
			v[j] = RunEvent{k, uint32(j), int64(rng.Uint64())}
			if k&1 != 0 {
				for _, w := range v[:j] {
					if w.key&1 == 0 && w.key > k {
						want += w.weight * v[j].weight
					}
				}
			}
		}
		ref := slices.Clone(v)
		slices.SortStableFunc(ref, func(x, y RunEvent) int { return cmp.Compare(x.key, y.key) })
		result, _, got := orderEvents(v, make([]RunEvent, len(v)))
		if !slices.Equal(ref, result) || got != want {
			t.Fatal(i, ref, result, want, got)
		}
	}
}

func TestInitialOrder(t *testing.T) {
	v := []RunEvent{{4, 0, 12}, {5, 2, 11}, {1, 1, 4}, {3, 0, -9}, {5, 2, -10}, {1, 1, -4}, {2, 0, -2}, {4, 0, -1}}
	buf := slices.Clone(v)
	got, tmp := initialOrder(v, buf, 3)
	want := []RunEvent{{2, 0, -2}, {3, 0, -9}, {4, 0, 11}, {5, 2, 1}}
	clear(tmp)
	if !slices.Equal(want, got) || len(got) != len(tmp) {
		t.Fatal(got, tmp)
	}
}
