package orbit

// CompileTree fits the best signs and group offsets for a given
// column tree in the Arithmetic model. Parent indices are zero
// based. A parent of -1 denotes the constant zero root. The group
// labels follow CompileGroups. The order of parents is arbitrary.
// Neither the input nor the topology is retained by reference.
func CompileTree(a []int64, m, n int, labels []int, g int, parent []int, noSigns bool) (*Plan, error) {
	if len(parent) != n {
		return nil, ErrShape
	}
	w, err := prepare(a, m, n, labels, g, Options{Search: Exact, Objective: Arithmetic, NoSigns: noSigns})
	if err != nil {
		return nil, err
	}
	sets := linkSets(n)
	graph := make([]edge, n)
	for j, p := range parent {
		if p < -1 || p >= n {
			return nil, ErrShape
		}
		u, v := sets.root(p+1), sets.root(j+1)
		if u == v {
			return nil, ErrShape
		}
		sets.join(u, v)
		graph[j] = edge{p + 1, j + 1, w.distance(p+1, j+1, true)}
	}
	return w.emit(graph), nil
}
