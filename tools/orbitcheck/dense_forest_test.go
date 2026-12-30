package main

import (
	"math/bits"
	"testing"
)

// In one hash bucket the graph of acceptable pairs is arbitrary. Only
// scan unvisited points. A point that joined the search still gets a turn
// as a frontier vertex, even if its edge was redundant for the global DSU.
func TestDenseBucketForest(t *testing.T) {
	count, misses := 0, 0
	for n := 1; n <= 6; n++ {
		for code := 0; code < 1<<(n*(n-1)/2); code++ {
			var adj [6]uint
			k := 0
			for j := range n {
				adj[j] |= 1 << j
				for i := range j {
					if code&(1<<k) != 0 {
						adj[i] |= 1 << j
						adj[j] |= 1 << i
					}
					k++
				}
			}
			want := adj
			for i := range n {
				for j := range n {
					if want[j]&(1<<i) != 0 {
						want[j] |= want[i]
					}
				}
			}
			if want[0] != adj[0] {
				misses++
			}
			seen := [6]uint{}
			accepted := 0
			for left := uint(1<<n) - 1; left != 0; {
				seed := bits.TrailingZeros(left)
				front := uint(1 << seed)
				component := front
				left &^= front
				for front != 0 {
					i := bits.TrailingZeros(front)
					front &= front - 1
					for remaining := left; remaining != 0; remaining &= remaining - 1 {
						j := bits.TrailingZeros(remaining)
						if (seen[i]>>j|seen[j]>>i)&1 != 0 {
							t.Fatal("pair tested twice")
						}
						seen[i] |= 1 << j
						if adj[i]&(1<<j) != 0 {
							left &^= 1 << j
							component |= 1 << j
							front |= 1 << j
							accepted++
						}
					}
				}
				if component != want[seed] || accepted >= n {
					t.Fatal("incorrect component or scan count", n, code)
				}
			}
			count++
		}
	}
	if count != 33867 || misses != 30606 {
		t.Fatal(count, misses)
	}
}

var denseEnds = [6][2]int{{0, 1}, {0, 2}, {0, 3}, {1, 2}, {1, 3}, {2, 3}}

func denseJoin(label *[4]int, x, y int) {
	for j, a := range label {
		if a == x {
			label[j] = y
		}
	}
}

// Ties go to the larger edge ID. This deliberately gives root edges
// low priority to expose the arithmetic-price corner case.
func denseTree(mask int, price [6]int) (int, int) {
	label := [4]int{0, 1, 2, 3}
	tree, weight := 0, 0
	for range 3 {
		e := -1
		for j, v := range denseEnds {
			if mask&(1<<j) != 0 && label[v[0]] != label[v[1]] && (e < 0 || price[j] <= price[e]) {
				e = j
			}
		}
		if e < 0 {
			panic("disconnected test graph")
		}
		denseJoin(&label, label[denseEnds[e][0]], label[denseEnds[e][1]])
		weight += price[e]
		tree |= 1 << e
	}
	return tree, weight
}

// Small oracle for the cut reduction. Deliberately pick an expensive
// admissible outgoing edge for each component. Enumerating all red/blue
// assignments replaces conditional expectations only in this finite test.
func denseCutCost(price [6]int) int {
	label := [4]int{0, 1, 2, 3}
	total := 0
	for components := 4; components > 1; {
		cheapest := [4]int{99, 99, 99, 99}
		for j, v := range denseEnds {
			x, y := label[v[0]], label[v[1]]
			if x != y {
				cheapest[x] = min(cheapest[x], price[j])
				cheapest[y] = min(cheapest[y], price[j])
			}
		}
		to := [4]int{-1, -1, -1, -1}
		var cost [4]int
		for j, v := range denseEnds {
			for i := range 2 {
				x, y := label[v[i]], label[v[1-i]]
				if x != y && cost[x] <= price[j] && price[j] <= 2*cheapest[x] {
					to[x], cost[x] = y, price[j]
				}
			}
		}
		best := 0
		for red := range 16 {
			sources := 0
			for x, y := range to {
				if y >= 0 && red&(1<<x) != 0 && red&(1<<y) == 0 {
					sources |= 1 << x
				}
			}
			if bits.OnesCount(uint(sources)) > bits.OnesCount(uint(best)) {
				best = sources
			}
		}
		if 4*bits.OnesCount(uint(best)) < components {
			panic("no progress")
		}
		for x, y := range to {
			if best&(1<<x) != 0 {
				denseJoin(&label, x, y)
				total += cost[x]
				components--
			}
		}
	}
	return total
}

func TestDenseForestOverlay(t *testing.T) {
	failWithoutStar := 0
	for code := range 729 { // all 3^6 distance assignments, even nonmetric ones
		var d, a [6]int
		z := code
		for j := range d {
			d[j], z = z%3, z/3
			a[j] = 2 * d[j]
			if j >= 3 {
				a[j]++
			}
		}
		_, optimum := denseTree(63, d)
		_, arithmetic := denseTree(63, a)
		if denseCutCost(a) > 2*arithmetic || denseCutCost(d) > 2*optimum {
			t.Fatal("cut exchange", d)
		}
		for mask := range 64 {
			h, f := d, d
			for j := range d {
				if mask&(1<<j) == 0 {
					h[j] *= 2
				} else {
					f[j] *= 2
				}
			}
			u, _ := denseTree(63, h)
			v, _ := denseTree(63, f)
			// For every edge min(h,f)=d. The two forests together
			// should therefore recover the optimum after reweighting.
			if _, w := denseTree(u|v, d); w != optimum {
				t.Fatal("missed bottleneck", d, mask)
			}
			if _, w := denseTree(u|v|7, a); w != arithmetic {
				t.Fatal("arithmetic optimum", d, mask)
			}
			if _, w := denseTree(u|7, a); w > 2*arithmetic {
				t.Fatal("root star", d, mask)
			}
			if _, w := denseTree(u, a); w > 2*arithmetic {
				failWithoutStar++
			}
		}
	}
	if failWithoutStar != 1534 {
		t.Fatal(failWithoutStar)
	}
}
