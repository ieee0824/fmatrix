package rowsum

// Each output requests every input except one, with no omission
// repeated. Recognize this after graph reductions, independent of the
// original row order, values and column order. The 3n-6 construction
// is classical. It beats any common prefix order for large n.
func missing(a relation) (circuit, bool) {
	n := a.cols
	if n < 3 || a.rows != n || len(a.edges)/n != n-1 || len(a.edges)%n != 0 {
		return circuit{}, false
	}
	rows := make([]int, n)
	used := make([]int, n)
	var all int
	for i := range n {
		all ^= i
	}
	for _, e := range a.edges {
		rows[e.row] ^= e.col
		used[e.row]++
	}
	seen := make([]bool, n)
	for i := range n {
		x := rows[i] ^ all
		if used[i] != n-1 || x >= n || seen[x] {
			return circuit{}, false
		}
		seen[x] = true
		rows[i] = x
	}
	c := start(n, n)
	left := make([]id, n)
	for j := 1; j < n; j++ {
		left[j] = c.add(left[j-1], id(j))
	}
	var right id
	for j := n - 1; j >= 0; j-- {
		left[j] = c.add(left[j], right)
		if j > 0 {
			right = c.add(right, id(j+1))
		}
	}
	for i, x := range rows {
		c.out[i] = left[x]
	}
	c.lower = 3*n - 6
	return c, true
}
