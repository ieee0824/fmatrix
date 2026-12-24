package corner

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestStarHistories(t *testing.T) {
	r := rand.New(rand.NewPCG(137, 467))
	signal := func(n int) []int32 {
		out := make([]int32, n)
		for i := range out {
			out[i] = int32(r.IntN(5) - 2)
		}
		return out
	}
	for range 120 {
		m, k, n := r.IntN(9)+1, r.IntN(23)+1, r.IntN(10)+1
		a, _ := Pack(signal(m*k), m, k)
		b, _ := Pack(signal(k*n), k, n)
		p, err := PrepareStars(a, b)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range p.left {
			for kind, head := range x.head {
				want := make([]int, n)
				for id, y := range p.right {
					switch kind {
					case closeRight:
						if y.from < x.to && x.to < y.to {
							want[y.owner] = id + 1
						}
					case crossStart:
						if y.from < x.from && x.from < y.to {
							want[y.owner] = id + 1
						}
					case firstStart:
						if y.from >= x.from && want[y.owner] == 0 {
							want[y.owner] = id + 1
						}
					case lastStart:
						if y.from < x.to {
							want[y.owner] = id + 1
						}
					}
				}
				versions := [histories]uint32{descending(x.to), ascending(x.from), descending(x.from), ascending(x.to)}
				got := make([]int, n)
				var prev int32
				for link := head; link != 0; {
					node := p.index[kind][link]
					y := p.right[node.item]
					score := [histories]int32{y.to, -y.from, y.from, -y.from}[kind]
					if link != head && score < prev || got[y.owner] != 0 {
						t.Fatal("bad list", x, y, kind)
					}
					prev = score
					got[y.owner] = node.item + 1
					link = node.then(versions[kind])
				}
				if !slices.Equal(got, want) {
					t.Fatal("wrong snapshot", kind, x, got, want)
				}
			}
		}
	}
}
