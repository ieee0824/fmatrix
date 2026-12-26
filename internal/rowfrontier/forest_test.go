package rowfrontier

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// enumerate explicitly selects every subset of ordinary edges. It checks
// cycles by relabelling entire components and tries every vertex for a
// component's single edge to the virtual root.
func enumerate(fees []int64, edges []Edge) []int64 {
	n := len(fees)
	best := make([]int64, n+1)
	for i := range best {
		best[i] = math.MaxInt64
	}
	comp := make([]int, n)
	cheapest := make([]int64, n)
outer:
	for subset := 0; subset < 1<<len(edges); subset++ {
		q := bits.OnesCount(uint(subset))
		if n > 0 && q >= n {
			continue
		}
		for i := range comp {
			comp[i], cheapest[i] = i, math.MaxInt64
		}
		total := int64(0)
		for i, e := range edges {
			if subset>>i&1 == 0 {
				continue
			}
			a, b := comp[e.U], comp[e.V]
			if a == b {
				continue outer
			}
			for k, c := range comp {
				if c == b {
					comp[k] = a
				}
			}
			total += e.Cost
		}
		for i, c := range comp {
			cheapest[c] = min(cheapest[c], fees[i])
		}
		for _, v := range cheapest {
			if v < math.MaxInt64 {
				total += v
			}
		}
		best[q] = min(best[q], total)
	}
	for best[len(best)-1] == math.MaxInt64 {
		best = best[:len(best)-1]
	}
	return best
}

func checkForest(t *testing.T, fees []int64, edges []Edge) {
	want := enumerate(fees, edges)
	f := Build(fees, slices.Clone(edges))
	total := f.Separate
	if len(f.Merges)+1 != len(want) {
		t.Fatalf("wrong component count: %v, %v", f, want)
	}
	for q, cost := range want {
		if q > 0 {
			total -= f.Merges[q-1].Gain
		}
		if total != cost {
			t.Fatalf("fees %v edges %v: q=%d got %d, want %d; %+v", fees, edges, q, total, cost, f)
		}
		deg := f.degrees(fees, q)
		sum := 0
		for _, d := range deg {
			if d < 1 {
				t.Fatal("isolated vertex")
			}
			sum += d
		}
		if sum != len(fees)+q {
			t.Fatal("degree sum")
		}
	}
	// Try every integral discount in an interval across all the small
	// costs, including equality at either side of a repeated breakpoint.
	for discount := int64(-6); discount <= 6; discount++ {
		naive := int64(math.MaxInt64)
		for q, cost := range want {
			naive = min(naive, cost-int64(len(fees)-q)*discount)
		}
		value := f.Separate - int64(len(fees))*discount
		for _, x := range f.Merges {
			value -= max(0, x.Gain-discount)
		}
		if value != naive {
			t.Fatalf("discount %d: got %d want %d", discount, value, naive)
		}
	}
}

func TestAllFourVertexCosts(t *testing.T) {
	for code := range 59049 { // 3^10 labelled combinations of roots and ordinary edges
		fees := make([]int64, 4)
		var edges []Edge
		k := code
		for i := range fees {
			fees[i], k = int64(k%3)-1, k/3
			for j := 0; j < i; j++ {
				edges = append(edges, Edge{j, i, int64(k%3) - 1})
				k /= 3
			}
		}
		checkForest(t, fees, edges)
	}
}

func TestArbitraryForests(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261226, 104))
	for range 1400 {
		n := rng.IntN(10)
		fees := make([]int64, n)
		for i := range fees {
			fees[i] = int64(rng.IntN(9)) - 4
		}
		var edges []Edge
		if n > 0 {
			// Include isolated vertices, self loops and parallel edges.
			for m := rng.IntN(13); m > 0; m-- {
				edges = append(edges, Edge{rng.IntN(n), rng.IntN(n), int64(rng.IntN(9)) - 4})
			}
		}
		checkForest(t, fees, edges)
	}
	checkForest(t, []int64{MaxCost, -MaxCost, MaxCost}, []Edge{{0, 1, -MaxCost}, {1, 2, MaxCost}})
}

func TestInvalidInput(t *testing.T) {
	for _, f := range []func(){
		func() { Build(make([]int64, MaxRows+1), nil) },
		func() { Build([]int64{-MaxCost - 1}, nil) },
		func() { Build(nil, []Edge{{0, 0, 0}}) },
		func() { Build([]int64{1, 2}, []Edge{{0, 1, MaxCost + 1}}) },
	} {
		mustReject(t, f)
	}
}

func mustReject(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("accepted invalid input")
		}
	}()
	f()
}
