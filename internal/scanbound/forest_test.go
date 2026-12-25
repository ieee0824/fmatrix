package scanbound

import (
	"math"
	"math/bits"
	"slices"
	"testing"
)

// Subset DP over the last emitted row, independent of the parent forest.
// Every permutation and every choice of restarts is allowed.
func exactForestScan(start []int64, edge func(int, int) int64) int64 {
	n := len(start)
	dp := make([]int64, n<<n)
	for set := 1; set < 1<<n; set++ {
		for v := range n {
			if set&(1<<v) == 0 {
				continue
			}
			prev := set ^ (1 << v)
			best := start[v]
			if prev != 0 {
				best = math.MaxInt64
				for u := range n {
					if prev&(1<<u) != 0 {
						best = min(best, dp[prev*n+u]+min(start[v], edge(u, v)))
					}
				}
			}
			dp[set*n+v] = best
		}
	}
	return slices.Min(dp[len(dp)-n:])
}

func forestDistance(rows []uint64) func(int, int) int64 {
	return func(i, j int) int64 { return int64(bits.OnesCount64(rows[i] ^ rows[j])) }
}

// Prim with a virtual root already selected. An initial edge costs start[v].
func minimumForest(start []int64, edge func(int, int) int64) []int {
	p := make([]int, len(start))
	key := slices.Clone(start)
	for i := range p {
		p[i] = -1
	}
	for range p {
		v := -1
		for i, d := range key {
			if d >= 0 && (v == -1 || d < key[v]) {
				v = i
			}
		}
		key[v] = -1
		for i, d := range key {
			if d >= 0 && edge(v, i) < d {
				p[i], key[i] = v, edge(v, i)
			}
		}
	}
	return p
}

func checkForest(t *testing.T, rows []uint64, start []int64, parent []int, treeMetric bool) {
	t.Helper()
	edge := forestDistance(rows)
	seen := make([]bool, len(parent))
	var total, relaxed int64
	for _, tr := range ForestScan(start, parent, edge) {
		if tr.Split < 1 || tr.Split > len(tr.Order) || tr.Order[0] != tr.Root {
			t.Fatal("invalid split", parent, tr)
		}
		var cost, weight, diameter, leaves int64
		for i, v := range tr.Order {
			root := v
			for parent[root] != -1 {
				root = parent[root]
			}
			if seen[v] || root != tr.Root {
				t.Fatal("duplicate or wrong component", parent, tr)
			}
			seen[v] = true
			if !slices.Contains(parent, v) {
				leaves++
			}
			if v == root {
				weight += start[v]
			} else {
				weight += edge(v, parent[v])
			}
			if i == 0 || i == tr.Split {
				cost += start[v]
			} else {
				cost += edge(v, tr.Order[i-1])
			}
			if treeMetric {
				diameter = max(diameter, start[v])
				for _, w := range tr.Order[:i] {
					diameter = max(diameter, edge(v, w))
				}
			}
		}
		if tr.Weight != weight || tr.Cost != cost || int64(tr.Leaves) != leaves {
			t.Fatal("accounting", rows, parent, tr)
		}
		// In a tree metric every shortcut and the second start have
		// exactly their tree-walk cost. Independently check the diameter.
		if treeMetric && (tr.Diameter != diameter || cost != 2*weight-diameter) {
			t.Fatal("tree metric", parent, tr, diameter)
		}
		if cost > 2*weight-tr.Diameter || (leaves+1)*tr.Diameter < 2*weight {
			t.Fatal("diameter or leaf bound", rows, parent, tr)
		}
		total += cost
		relaxed += weight
	}
	if slices.Contains(seen, false) {
		t.Fatal("omitted row", parent)
	}
	// For these inputs the given forest is minimum. Any scan with
	// arbitrary restarts is itself a feasible rooted forest.
	opt := exactForestScan(start, edge)
	if opt < relaxed || opt > total {
		t.Fatal("optimum outside bounds", rows, parent, relaxed, opt, total)
	}
}

func TestForestAllShapes(t *testing.T) {
	// Encode each row by the set of edges on its path to the virtual
	// root. Hamming differences now give the exact tree distances.
	const n = 6
	count := 0
next:
	for code := range 117649 { // (n+1)^n parent arrays, including cycles
		var rows [n]uint64
		var start [n]int64
		var parent [n]int
		q := code
		for v := range n {
			parent[v], q = q%(n+1)-1, q/(n+1)
		}
		for v := range n {
			for u := v; u != -1; u = parent[u] {
				if rows[v]&(1<<u) != 0 {
					continue next
				}
				rows[v] |= 1 << u
				start[v]++
			}
		}
		checkForest(t, rows[:], start[:], parent[:], true)
		count++
	}
	if count != 16807 { // Cayley's (n+1)^(n-1)
		t.Fatal("rooted forests", count)
	}
}

func TestForestAllSubsets(t *testing.T) {
	// Five rows, three references, including zero and identical rows.
	for code := range 1 << 15 {
		var rows [5]uint64
		var start [5]int64
		for i := range rows {
			rows[i] = uint64(code>>(3*i)) & 7
		}
		for _, fee := range []int64{0, 2} {
			for v, mask := range rows {
				start[v] = fee + int64(bits.OnesCount64(mask))
			}
			parent := minimumForest(start[:], forestDistance(rows[:]))
			checkForest(t, rows[:], start[:], parent, false)
		}
	}
}

func TestForestSharpStars(t *testing.T) {
	for m := 1; m <= 10; m++ {
		rows := []uint64{1}
		start := []int64{1}
		parent := []int{-1}
		for i := 1; i <= m; i++ {
			rows = append(rows, 1|1<<i)
			start = append(start, 2)
			parent = append(parent, 0)
		}
		edge := forestDistance(rows)
		tr := ForestScan(start, parent, edge)[0]
		opt := exactForestScan(start, edge)
		if tr.Leaves != m || tr.Weight != int64(m+1) || tr.Diameter != 2 ||
			tr.Cost != opt || opt != int64(2*m) {
			t.Fatal("star", m, tr, opt)
		}
	}
}

func TestForestMissingShortcuts(t *testing.T) {
	// Charge at least a restart for every leaf-to-leaf transition.
	// The start costs remain Lipschitz, but 8 > 1+1 breaks the triangle
	// inequality. Even the optimum costs more than 3/2 of this tree.
	start := []int64{7, 8, 8, 8}
	edge := func(i, j int) int64 {
		if i == j {
			return 0
		}
		if i == 0 || j == 0 {
			return 1
		}
		return 8
	}
	tr := ForestScan(start, []int{-1, 0, 0, 0}, edge)[0]
	opt := exactForestScan(start, edge)
	if tr.Weight != 10 || opt != 18 || 2*opt <= 3*tr.Weight {
		t.Fatal("expected counterexample", tr, opt)
	}
}
