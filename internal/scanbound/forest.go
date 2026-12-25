// Package scanbound studies reference counts for scans that can visit rows
// in arbitrary order. It does not model the cost of storing that order.
package scanbound

// ScanTree covers one rooted tree. Order[:Split] and Order[Split:] are
// independent, one-way scans. The second is empty for a single scan.
// Leaves counts row vertices with no children. Weight and Diameter include
// one extra edge, from a private virtual leaf to Root, of weight start[Root].
type ScanTree struct {
	Root, Leaves     int
	Weight, Diameter int64
	Order            []int
	Split            int
	Cost             int64
}

// ForestScan turns each component of parent (-1 marks roots) into at most
// two scans. Each row appears once. Time and space are linear in the number
// of rows, counting each edge query as one operation.
//
// Cost <= 2*Weight-Diameter if edge is a pseudometric on all row pairs
// in the component and start[child] <= start[parent]+edge(parent,child).
// The caller supplies nonnegative costs with twice the weight fitting in
// int64. Metric assumptions are not checked.
func ForestScan(start []int64, parent []int, edge func(int, int) int64) []ScanTree {
	if len(start) != len(parent) {
		panic("scanbound: unequal start and parent lengths")
	}
	children := make([][]int, len(parent))
	for v, p := range parent {
		if p != -1 {
			children[p] = append(children[p], v)
		}
	}
	depth := make([]int64, len(parent))
	last := make([]int, len(parent))
	for i := range last {
		last[i] = -1
	}
	var trees []ScanTree
	visited := 0
	for root, p := range parent {
		if p != -1 {
			continue
		}
		t := ScanTree{Root: root, Weight: start[root]}
		// Find the longest path between two row leaves by considering
		// the deepest leaves of two distinct child subtrees at each fork.
		var a, b, fork int
		var farthest func(int) int
		farthest = func(v int) int {
			if len(children[v]) == 0 {
				t.Leaves++
				return v
			}
			first, second := -1, -1
			for _, u := range children[v] {
				w := edge(v, u)
				t.Weight += w
				depth[u] = depth[v] + w
				f := farthest(u)
				if first == -1 || depth[f] > depth[first] {
					first, second = f, first
				} else if second == -1 || depth[f] > depth[second] {
					second = f
				}
			}
			if second != -1 {
				d := depth[first] + depth[second] - 2*depth[v]
				if d > t.Diameter {
					t.Diameter, a, b, fork = d, first, second, v
				}
			}
			return first
		}
		// The other possible diameter starts at the virtual leaf.
		depth[root] = start[root]
		if f := farthest(root); depth[f] >= t.Diameter {
			t.Diameter, a, b = depth[f], f, -1
		}

		// Defer each diameter arm until its other branches are done.
		// Detach the second arm below the fork so the two scans do not
		// duplicate any row, even along their common prefix.
		for v := a; v != root; v = parent[v] {
			last[parent[v]] = v
		}
		secondRoot := b
		if b != -1 {
			for parent[secondRoot] != fork {
				last[parent[secondRoot]] = secondRoot
				secondRoot = parent[secondRoot]
			}
		}
		var emit func(int)
		emit = func(v int) {
			t.Order = append(t.Order, v)
			for _, u := range children[v] {
				if u != secondRoot && u != last[v] {
					emit(u)
				}
			}
			if last[v] != -1 {
				emit(last[v])
			}
		}
		emit(root)
		t.Split = len(t.Order)
		if secondRoot != -1 {
			emit(secondRoot)
		}
		for i, v := range t.Order {
			if i == 0 || i == t.Split {
				t.Cost += start[v]
			} else {
				t.Cost += edge(t.Order[i-1], v)
			}
		}
		visited += len(t.Order)
		trees = append(trees, t)
	}
	if visited != len(parent) {
		panic("scanbound: parent cycle")
	}
	return trees
}
