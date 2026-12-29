//go:build exhaustive

package blockstar

import (
	"math"
	"math/bits"
	"slices"
	"testing"
)

// Connected examples where the number of different boundary choices
// is forced, even with only one pattern and no local permutations.
func TestBoundaryWitnesses(t *testing.T) {
	type witness struct {
		width          []int
		edges          [][3]int
		mu, beta       int
		want           []int
		mul, add, cost int
		atMost         []int // minima for using at most 1, 2, ... distinct boundaries
	}
	five := [][3]int{{0, 0, 1}, {0, 1, 1}, {0, 2, 1}, {1, 0, 1}, {2, 0, 1}}
	mid := append([][3]int(nil), five...)
	mid[0][2] = 2
	tree := [][3]int{
		{0, 1, 1}, {0, 2, 1}, {0, 3, 2}, {1, 3, 2},
		{1, 4, 2}, {1, 0, 1}, {2, 0, 1}, {3, 0, 1},
	}
	nine := [][3]int{
		{0, 1, 2}, {0, 2, 2}, {0, 3, 2}, {1, 3, 2}, {0, 4, 2},
		{1, 4, 2}, {1, 0, 2}, {2, 0, 2}, {3, 0, 2},
	}
	cases := []witness{
		{[]int{2, 1}, five[:4], 1, 1, []int{1, 0, 0, 1}, 4, 5, 9, []int{10, 9}},
		{[]int{2, 1, 2}, five, 1, 1, []int{1, 0, 0, 2, 2}, 8, 5, 13, []int{17, 14, 13}},
		{[]int{2, 1, 2}, mid, 1, 0, []int{1, 0, 0, 2, 2}, 9, 5, 9, []int{13, 10, 9}},
		{[]int{3, 2, 3}, five, 0, 1, []int{1, 0, 0, 2, 2}, 24, 19, 19, []int{25, 20, 19}},
		{[]int{9, 2, 2, 1, 2}, tree, 1, 1, []int{0, 0, 1, 1, 1, 3, 4, 4}, 102, 87, 189, []int{228, 191, 190, 189, 189}},
		{[]int{19, 3, 2, 3}, nine, 1, 1, []int{0, 0, 1, 1, 1, 1, 2, 3, 3}, 322, 267, 589, []int{669, 592, 590, 589}},
	}
	for _, v := range cases {
		var blocks []Block
		m, k := 0, 0
		for _, a := range v.edges {
			m = max(m, 1+a[0])
			k = max(k, 1+a[1])
			blocks = append(blocks, Block{Row: a[0], Col: a[1], Scale: int64(a[2])})
		}
		g := oneGrid(v.width, m, k, blocks)
		o := StageOptions{Multiply: uint32(v.mu), Add: uint32(v.beta)}
		got, e := g.PlanStages([][]int{v.width}, o)
		if e != nil || !slices.Equal(got.Boundary, v.want) || got.Cost != uint64(v.cost) || got.Multiplies != uint64(v.mul) || got.Additions != uint64(v.add) {
			t.Fatal(got, v, e)
		}
		best := make([]int, len(v.width))
		for i := range best {
			best[i] = math.MaxInt
		}
		x := make([]int, len(v.edges))
		count, wins := 0, 0
		var visit func(int, uint)
		visit = func(j int, mask uint) {
			if j < len(x) {
				for d := range v.width {
					x[j] = d
					visit(j+1, mask|1<<d)
				}
				return
			}
			count++
			z, _, _ := stageBrute(g, v.width, o, x)
			if z == got.Cost {
				wins++
			}
			i := bits.OnesCount(mask) - 1
			best[i] = min(best[i], int(z))
		}
		visit(0, 0)
		for i := 1; i < len(best); i++ {
			best[i] = min(best[i], best[i-1])
		}
		if !slices.Equal(best, v.atMost) || wins != 1 {
			t.Fatal(best, v, wins)
		}
		t.Log(v.width, "assignments", count, "best", best)
	}
}
