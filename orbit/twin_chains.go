package orbit

// Chains returns an independent plan for the same product. Within
// each component it links vertices in preorder, visiting siblings in
// increasing physical index. Each original term creates at most four
// corners before cancellation. The transfer counts and Lower stay
// unchanged. Time and space are O(rows + cols + terms), including
// the output. No access to the original matrix is needed.
func (p *TwinPlan) Chains() *TwinPlan {
	if p == nil {
		return nil
	}
	row, r := twinChainAxis(p.m, p.row, false)
	col, c := twinChainAxis(p.n, p.col, true)
	return &TwinPlan{
		m: p.m, n: p.n, bound: p.bound,
		row: row, col: col, terms: twinChainTerms(p.terms, r, c),
	}
}

// An encoded vertex is signed and one-based. Zero means absent.
func twinChainIndex(v int32) int32 {
	if v < 0 {
		return -v - 1
	}
	return v - 1
}

// Each column u of D_chain P_tree has +1 at u and at most one
// other entry, at exit[u] immediately after u's subtree. Its sign
// is minus the product of the root signs at u and at that exit.
func twinChainAxis(n int, steps []twinStep, transpose bool) ([]twinStep, []int32) {
	parent := make([]int32, n)
	for _, e := range steps {
		if transpose {
			p := e.dst + 1
			if e.src < 0 {
				p = -p
			}
			parent[twinChainIndex(e.src)] = p
		} else {
			parent[e.dst] = e.src
		}
	}

	// Build child lists in reverse index order. On entering a last
	// child, inherit its parent's exit, so traversal needs no stack.
	first := make([]int32, n)
	exit := make([]int32, n)
	for i := n - 1; i >= 0; i-- {
		if p := twinChainIndex(parent[i]); p >= 0 {
			exit[i], first[p] = first[p], int32(i+1)
		}
	}
	out := make([]twinStep, len(steps))
	used := 0
	for root, link := range parent {
		if link != 0 {
			continue
		}
		prev := int32(-1)
		for u := int32(root); u >= 0; {
			if p := twinChainIndex(parent[u]); p >= 0 {
				// Reuse the parent sign bit for the root-to-u sign.
				if parent[p] < 0 {
					parent[u] = -parent[u]
				}
				if exit[u] == 0 {
					exit[u] = exit[p]
				}
			}
			if prev >= 0 {
				dst, src, pos := u, prev+1, used
				if transpose {
					dst, src, pos = prev, u+1, len(out)-1-used
				}
				if (parent[u] < 0) != (parent[prev] < 0) {
					src = -src
				}
				out[pos] = twinStep{dst, src}
				used++
			}
			prev = u
			if first[u] != 0 {
				u = first[u] - 1
			} else {
				u = exit[u] - 1
			}
		}
	}
	for i, v := range exit {
		if v != 0 && (parent[i] < 0) == (parent[v-1] < 0) {
			exit[i] = -v
		}
	}
	return out, exit
}

// Bucket original terms by row, and incoming row exits by target.
// The row exits are scratch and are consumed here. A touched list
// keeps the work proportional to contributions, even for empty rows.
// The second pass allocates exactly the retained term count.
func twinChainTerms(terms []twinTerm, rowExit, colExit []int32) []twinTerm {
	if len(terms) == 0 {
		return nil
	}
	head := make([]int, len(rowExit))
	next := make([]int, len(terms))
	for k := len(terms) - 1; k >= 0; k-- {
		i := terms[k].row
		next[k], head[i] = head[i], k+1
	}
	incoming := make([]int32, len(rowExit))
	for u, v := range rowExit {
		if v == 0 {
			continue
		}
		i := twinChainIndex(v)
		src := int32(u + 1)
		if v < 0 {
			src = -src
		}
		rowExit[u], incoming[i] = incoming[i], src
	}
	sum := make([]int64, len(colExit))
	seen := make([]bool, len(colExit))
	touched := make([]int32, 0, len(colExit))
	add := func(j int32, value int64) {
		if !seen[j] {
			touched = append(touched, j)
			seen[j] = true
		}
		sum[j] += value
	}
	fold := func(i int32, negative bool) {
		for k := head[i]; k != 0; k = next[k-1] {
			t := terms[k-1]
			value := t.value
			if negative {
				value = -value
			}
			add(t.col, value)
			if v := colExit[t.col]; v != 0 {
				if v < 0 {
					value = -value
				}
				add(twinChainIndex(v), value)
			}
		}
	}
	visit := func(out []twinTerm) int {
		count := 0
		for i, first := range incoming {
			fold(int32(i), false)
			for v := first; v != 0; {
				u := twinChainIndex(v)
				fold(u, v < 0)
				v = rowExit[u]
			}
			for _, j := range touched {
				if sum[j] != 0 {
					if out != nil {
						out[count] = twinTerm{int32(i), j, sum[j]}
					}
					count++
				}
				sum[j], seen[j] = 0, false
			}
			touched = touched[:0]
		}
		return count
	}
	out := make([]twinTerm, visit(nil))
	visit(out)
	return out
}
