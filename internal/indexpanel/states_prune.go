//go:build !armprobe

package indexpanel

// prunePasses takes a topological sequence grouped into broadcast steps
// (phase, column). It keeps a subsequence sufficient for every root-to-leaf
// path. Within one path each column occurs at most once. This permits firing
// every ready edge with a given label at the same time.
//
// One backward and one forward pass take O(len(edges)+len(word)) time and
// space, in addition to the caller's sort. This is inclusion-minimal among
// subsequences of this particular word, not necessarily shortest.
func prunePasses(edges []stateEdge) {
	if len(edges) == 0 {
		return
	}
	var word []int
	incoming := make(map[stateSet]int, len(edges))
	for i, e := range edges {
		if i == 0 || e.phase != edges[i-1].phase || e.col != edges[i-1].col {
			word = append(word, e.col)
		}
		incoming[e.to] = i + 1
	}

	type links struct {
		parent, child, sibling int // one-based edge numbers, zero is the root
		pending, last          int
	}
	graph := make([]links, len(edges)+1)
	var ready [128][]int
	for i, e := range edges {
		p := incoming[e.from]
		graph[i+1] = links{parent: p, sibling: graph[p].child}
		graph[p].child = i + 1
		graph[p].pending++
	}
	for i, e := range edges {
		if graph[i+1].pending == 0 {
			ready[e.col] = append(ready[e.col], i+1)
		}
	}

	// Place each edge as far right as all its children permit. Histogram
	// the resulting deadlines. Each edge enters a bucket exactly once.
	due := make([]int, len(word))
	for i := len(word) - 1; i >= 0; i-- {
		col := word[i]
		due[i] = len(ready[col])
		for _, id := range ready[col] {
			l := &graph[id]
			l.last = i
			p := l.parent
			graph[p].pending--
			if p != 0 && graph[p].pending == 0 {
				c := edges[p-1].col
				ready[c] = append(ready[c], p)
			}
		}
		ready[col] = ready[col][:0]
	}
	if graph[0].pending != 0 {
		panic("invalid state schedule")
	}

	expose := func(p int) {
		for j := graph[p].child; j != 0; j = graph[j].sibling {
			c := edges[j-1].col
			ready[c] = append(ready[c], j)
		}
	}
	expose(0)
	left := len(edges)
	for i, col := range word {
		// If no remaining edge is due, then the unused suffix alone
		// still contains a legal embedding. Otherwise this step is forced.
		if due[i] == 0 {
			continue
		}
		for _, id := range ready[col] {
			edges[id-1].phase = i
			due[graph[id].last]--
			expose(id)
			left--
		}
		ready[col] = ready[col][:0]
		if due[i] != 0 {
			panic("missed state deadline")
		}
	}
	if left != 0 {
		panic("incomplete state schedule")
	}
}
