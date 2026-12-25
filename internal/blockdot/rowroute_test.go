//go:build chainbench || armprobe

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkRouteProduct(t *testing.T, a, b []int8, m, k, r, objective int) *RowRoute4 {
	t.Helper()
	plan, err := PackRowRoute4(a, m, k, r, objective)
	if err != nil {
		t.Fatal(err)
	}
	want := oracle4(a, b, m, k)
	work := make([]uint32, plan.WorkLen4()+1)
	dst := make([]int32, 4*m+1)
	for i := range work {
		work[i] = 0xfa743c91
	}
	for i, v := range want {
		dst[i] = ^v
	}
	dst[4*m] = 713
	if err := plan.Mul4(dst[:m*4], b, work[:len(work)-1]); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(dst[:4*m], want) || dst[4*m] != 713 || work[len(work)-1] != 0xfa743c91 {
		t.Fatal("product", m, k, r, objective, plan.stats, dst[:min(len(dst), 25)], want[:min(len(want), 25)])
	}
	if k <= 8192 && plan.WorkLen4() != 0 {
		t.Fatal("single-slab scratch")
	}
	if plan.Bytes() != 4*(len(plan.desc)+len(plan.data)+len(plan.order)) ||
		len(plan.data) != plan.stats.Pairs-2*plan.stats.Short-plan.stats.Long ||
		plan.stats.Pairs < plan.stats.Wide {
		t.Fatal("cost", plan.stats)
	}
	return plan
}

// Enumerate all parent functions on tiny graphs, reject cycles by
// following the links, and score every remaining directed traversal.
func routeTreeOracle(a []int8, m, k, r, objective int) (best, tree int) {
	zero := make([]int8, k)
	cost := make([][2]int, m*(m+1))
	for i := range m {
		for j := -1; j < m; j++ {
			p := zero
			if j >= 0 {
				p = a[j*k : (j+1)*k]
			}
			w, n := routeSmallCost(a[i*k:(i+1)*k], p)
			cost[i*(m+1)+1+j] = [2]int{w, n}
		}
	}
	link := make([]int, m)
	best, tree = 1<<30, 1<<30
	var visit func(int)
	visit = func(i int) {
		if i < m {
			for j := -1; j < m; j++ {
				if j == i || j >= 0 && max(i-j, j-i) > r {
					continue
				}
				link[i] = j
				visit(i + 1)
			}
			return
		}
		words, n := 0, 0
		fwd, rev := true, true
		for child, p := range link {
			for j, depth := p, 0; j >= 0; j, depth = link[j], depth+1 {
				if depth >= m {
					return
				}
			}
			x := cost[child*(m+1)+1+p]
			words += x[0]
			n += x[1]
			fwd = fwd && (p < child)
			rev = rev && (p < 0 || p > child)
		}
		if objective == RowRouteHamming {
			tree = min(tree, n)
			best = min(best, n)
		} else {
			tree = min(tree, words)
			if !fwd && !rev {
				if objective == RowRouteLocal {
					return
				}
				words += m
			}
			best = min(best, words)
		}
	}
	visit(0)
	return
}

func TestRowRouteAllParents(t *testing.T) {
	rng := rand.New(rand.NewPCG(255, 4))
	for trial := range 128 {
		m, r := 2+trial%4, 1+rng.IntN(5)
		const k = 24
		a, b := make([]int8, m*k), make([]int8, 4*k)
		values := []int8{0, 0, 0, 1, -128, 127, 5}
		for i := range a {
			a[i] = values[rng.IntN(len(values))]
		}
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		for _, mode := range []int{RowRouteBytes, RowRouteHamming, RowRouteLocal} {
			plan := checkRouteProduct(t, a, b, m, k, r, mode)
			best, tree := routeTreeOracle(a, m, k, r, mode)
			got, lower := plan.Bytes()/4-m, plan.stats.TreeWords
			if mode == RowRouteHamming {
				got, lower = plan.Records(), plan.stats.TreePairs
			}
			if got != best || lower != tree {
				t.Fatal(trial, mode, got, lower, best, tree, plan.stats)
			}
			radius := min(r, m-1)
			if plan.stats.Candidates != m+radius*m-radius*(radius+1)/2 {
				t.Fatal("edge count")
			}
		}
	}
}

func TestRowRouteInversion(t *testing.T) {
	// The row of weight seven is cheaper to store as a difference
	// with eight positions when those eight make one short group.
	const k = 32
	a := make([]int8, 2*k)
	for j := range 7 {
		a[4*(j/2)+j%2] = 1
	}
	a[k+13] = 1
	b := make([]int8, 4*k)
	for j := range b {
		b[j] = int8(71 * j)
	}
	h := checkRouteProduct(t, a, b, 2, k, 1, RowRouteHamming)
	d := checkRouteProduct(t, a, b, 2, k, 1, RowRouteBytes)
	if h.Bytes() != 40 || d.Bytes() != 36 || h.Records() != 8 || d.Records() != 9 || d.stats.Down != 1 {
		t.Fatal(h.stats, d.stats)
	}
}

func TestRowRouteMixed(t *testing.T) {
	rng := rand.New(rand.NewPCG(7420, 1217))
	for _, k := range []int{1, 3, 4, 7, 8, 19, 264, 8191, 8192, 8193, 16387, 24576, 131071} {
		const m = 9
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		for j := range k {
			// The middle row is a shared base, the others have disjoint
			// private ranges. Every second slab is a descending chain.
			for i := range m {
				if j/8192%2 == 0 {
					if j%11 == 0 || i != 4 && j%9 == i {
						a[i*k+j] = int8(j%127 + 1)
					}
				} else if (j % 11) >= i {
					a[i*k+j] = int8(71*j) | 1
				}
			}
		}
		for _, objective := range []int{RowRouteBytes, RowRouteLocal, RowRouteStar, RowRouteHamming} {
			q := checkRouteProduct(t, a, b, m, k, 8, objective)
			if k >= 8192 && (objective == RowRouteBytes || objective == RowRouteHamming) && q.stats.Trees == 0 {
				t.Fatal("missed interior hub", q.stats)
			}
			if objective == RowRouteLocal && q.WorkLen4() > 8*4 {
				t.Fatal("ring size")
			}
			if k >= 16384 && objective == RowRouteLocal && q.stats.Down == 0 {
				t.Fatal("no reverse", q.stats)
			}
		}
	}
}

func TestRowRouteLifetime(t *testing.T) {
	const m, k = 4, 8196
	a, b := make([]int8, m*k), make([]int8, 4*k)
	for i := range a {
		a[i] = -128
	}
	for i := range b {
		b[i] = -128
	}
	q := checkRouteProduct(t, a, b, m, k, 2, RowRouteBytes)
	clear(a)
	work := make([]uint32, q.WorkLen4())
	dst := make([]int32, m*4)
	if len(work) == 0 || q.Mul4(dst, b, work[1:]) != ErrShape || q.Mul4(dst[1:], b, work) != ErrShape || q.Mul4(dst, b[1:], work) != ErrShape {
		t.Fatal("shape")
	}
	if testing.AllocsPerRun(4, func() {
		if q.Mul4(dst, b, work) != nil {
			panic("shape")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
	for _, v := range dst {
		if v != 16384*k {
			t.Fatal("retained input", v)
		}
	}
	for _, arg := range [][4]int{{0, k, 1, RowRouteBytes}, {m, k, -1, RowRouteBytes}, {m, k, 16, RowRouteBytes}, {m, k, 1, -1}, {m, k, 1, 4}} {
		if p, e := PackRowRoute4(a, arg[0], arg[1], arg[2], arg[3]); p != nil || e != ErrShape {
			t.Fatal("invalid input", arg)
		}
	}
}
