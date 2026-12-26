//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestStatePruneWitness(t *testing.T) {
	const k = 5
	masks := []int{0, 2, 4, 8, 16, 17, 19}
	a := make([]int8, len(masks)*k)
	for i, v := range masks {
		for j := range k {
			a[i*k+j] = int8(v >> j & 1)
		}
	}
	c, _ := stateTranspose(a, len(masks), k)
	p := c.emit(statePath{count: 1, order: c.live, cuts: [8]byte{k}}, make([]byte, len(masks)), StateOptions{Sparse: true})
	stateVariants(t, p, a)
	g, orig, _ := prefixGraph(p.data[4:4+k], p.data[4+k:])
	for policy, want := range map[StateTreePolicy]int{
		StatePrefix: 23, StateParents: 24, StateSweeps: 24, StateCheapest: 23,
		StatePrune: 21, StateTight: 21,
	} {
		q := g.plan(orig, policy)
		if q.cost() != want {
			t.Fatal(policy, q.cost(), want, q.columns, q.writes)
		}
	}
}

func TestStatePruneAgainstDeletion(t *testing.T) {
	rng := rand.New(rand.NewPCG(754, 912))
	for it := range 300 {
		n := rng.IntN(9) + 1
		present := map[int]bool{0: true}
		var words [][]int
		var edges []stateEdge
		var paths [512][]int
		// Generate a tree by successively choosing an already present parent.
		for d := 1; d <= n; d++ {
			for v := 1; v < 1<<n; v++ {
				if bits.OnesCount(uint(v)) != d || rng.IntN(3) == 0 {
					continue
				}
				var choices []int
				for j := range n {
					if v>>j&1 != 0 && present[v^(1<<j)] {
						choices = append(choices, j)
					}
				}
				if len(choices) == 0 {
					continue
				}
				j := choices[rng.IntN(len(choices))]
				u := v ^ (1 << j)
				paths[v] = append(slices.Clone(paths[u]), j)
				words = append(words, paths[v])
				present[v] = true
				edges = append(edges, stateEdge{stateSet{uint64(u)}, stateSet{uint64(v)}, j, d})
			}
		}
		slices.SortStableFunc(edges, func(a, b stateEdge) int {
			if a.phase != b.phase {
				return a.phase - b.phase
			}
			return a.col - b.col
		})
		var original []int
		for i, e := range edges {
			if i == 0 || e.phase != edges[i-1].phase || e.col != edges[i-1].col {
				original = append(original, e.col)
			}
		}
		fits := func(x []int) bool {
			for _, w := range words {
				pos := 0
				for _, j := range x {
					if j == w[pos] {
						pos++
						if pos == len(w) {
							break
						}
					}
				}
				if pos != len(w) {
					return false
				}
			}
			return true
		}
		want := slices.Clone(original)
		for i := 0; i < len(want); {
			shorter := slices.Delete(slices.Clone(want), i, i+1)
			if fits(shorter) {
				want = shorter
			} else {
				i++
			}
		}
		prunePasses(edges)
		used := make([]bool, len(original))
		placed := map[stateSet]int{{}: -1}
		for _, e := range edges {
			if original[e.phase] != e.col || placed[e.from] >= e.phase {
				t.Fatal(it, "bad assignment")
			}
			used[e.phase] = true
			placed[e.to] = e.phase
		}
		var got []int
		for i, v := range used {
			if v {
				got = append(got, original[i])
			}
		}
		if !slices.Equal(got, want) {
			t.Fatal(it, got, want)
		}
	}
}

func TestStateRecordFullLayer(t *testing.T) {
	var code stateCode
	var src [256]byte
	for j := range src {
		src[j] = byte(j)
	}
	code.record(17, nil, src[:])
	if code.writes != 256 || len(code.columns) != 2 || !slices.Equal(code.ops[:2], []byte{0, 255}) ||
		!slices.Equal(code.ops[2:257], src[:255]) || !slices.Equal(code.ops[257:], []byte{0, 1, 255}) {
		t.Fatal("lost the last update")
	}
}
