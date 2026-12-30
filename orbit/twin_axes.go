package orbit

import "slices"

// All indices in an axis refer to distinct nonzero types up to a
// sign, except rep and copies which describe the original array.
// A copy is kept as a leaf, and a zero has no entry at all.
type twinAxis struct {
	rep, depth, match, parent []int
	copies                    []twinStep
	bound                     int
}

type twinWords struct {
	compiler // stable radix sort of an index slice using keys and tmp
	ids      []int
}

func newTwinWords(n int) *twinWords {
	return &twinWords{compiler: compiler{keys: make([]uint64, n), tmp: make([]int, n)}, ids: make([]int, n)}
}

// Sort signed types canonically without building a copy of A or its
// transpose. A self-negative word cannot decide the sign.
func (w *twinWords) axis(a []int64, m, n, step, stride int) twinAxis {
	var r twinAxis
	ids := w.ids[:0]
	signs := make([]int64, m)
	for i := range m {
		var sign int64
		for j := range n {
			x := a[i*step+j*stride]
			if x == 0 {
				continue
			}
			sign = 1
			if x != -x {
				if x < 0 {
					sign = -1
				}
				break
			}
		}
		if sign != 0 {
			ids = append(ids, i)
			signs[i] = sign
		}
	}
	r.bound = len(ids)
	for j := n - 1; j >= 0; j-- {
		for _, i := range ids {
			w.keys[i] = uint64(signs[i] * a[i*step+j*stride])
		}
		w.sort(ids)
	}
	head := -1
	for _, i := range ids {
		same := head >= 0
		if same {
			for j := range n {
				if signs[head]*a[head*step+j*stride] != signs[i]*a[i*step+j*stride] {
					same = false
					break
				}
			}
		}
		if !same {
			head = i
			r.rep = append(r.rep, i)
			continue
		}
		r.copies = append(r.copies, twinStep{int32(i), int32(head+1) * int32(signs[i]*signs[head])})
	}
	return r
}

func twinKey(x int64) uint64 { return min(uint64(x), uint64(-x)) }

// Scan the nonzero absolute classes of each representative. The
// number of classes is its depth in a separated matched product.
// If opposite depths are known, send the shallowest member of each
// class to visit. Ties at this depth contradict the reconstruction.
func (w *twinWords) classes(a []int64, r, c *twinAxis, step, stride int, visit func(i, j int)) bool {
	for i, b := range r.rep {
		ids := w.ids[:0]
		for j, u := range c.rep {
			v := a[b*step+u*stride]
			if v != 0 {
				ids = append(ids, j)
				w.keys[j] = twinKey(v)
			}
		}
		w.sort(ids)
		count := 0
		for left := 0; left < len(ids); {
			right := left + 1
			for right < len(ids) && w.keys[ids[right]] == w.keys[ids[left]] {
				right++
			}
			if visit != nil {
				best, tie := ids[left], false
				for _, j := range ids[left+1 : right] {
					switch {
					case c.depth[j] < c.depth[best]:
						best, tie = j, false
					case c.depth[j] == c.depth[best]:
						tie = true
					}
				}
				if tie {
					return false
				}
				visit(i, best)
			}
			count++
			left = right
		}
		if visit == nil {
			r.depth = append(r.depth, count)
			if count >= 2 {
				r.bound++
			}
		}
	}
	return true
}

func twinAxes(a []int64, m, n int) (*twinWords, twinAxis, twinAxis) {
	w := newTwinWords(max(m, n))
	r := w.axis(a, m, n, n, 1)
	c := w.axis(a, n, m, 1, n)
	w.classes(a, &r, &c, n, 1, nil)
	w.classes(a, &c, &r, 1, n, nil)
	return w, r, c
}

// TwinLower takes the stronger of a type bound and a connectivity
// bound. Both apply without hypotheses on the matrix. See the
// derivation for the two-tree Arithmetic model in ORBIT_TWIN.md.
func TwinLower(a []int64, m, n int) (int, error) {
	if !valid(m, n) || len(a) != m*n {
		return 0, ErrShape
	}
	_, r, c := twinAxes(a, m, n)
	return twinLower(a, n, &r, &c), nil
}

// The shallowest row that selected j is its partner. The other
// selected rows are exactly that row's ancestors. We need two scans
// in one direction and one in the other. Validation is completed by
// checking the support of the full mixed difference matrix.
func (w *twinWords) partners(a []int64, r, c *twinAxis, n int) bool {
	h := len(c.rep)
	c.match = make([]int, h)
	for j := range c.match {
		c.match[j] = -1
	}
	if !w.classes(a, r, c, n, 1, func(i, j int) {
		old := c.match[j]
		if old < 0 || r.depth[i] < r.depth[old] {
			c.match[j] = i
		}
	}) {
		return false
	}
	r.match = make([]int, h)
	for i := range r.match {
		r.match[i] = -1
	}
	for j, i := range c.match {
		if i < 0 || r.match[i] >= 0 {
			return false
		}
		r.match[i] = j
	}
	return true
}

func (w *twinWords) parents(a []int64, r, c *twinAxis, step, stride int) bool {
	r.parent = make([]int, len(r.rep))
	for i := range r.parent {
		r.parent[i] = -1
	}
	seen := make([]int, len(r.rep)+1)
	ok := w.classes(a, r, c, step, stride, func(i, j int) {
		ancestor := c.match[j]
		d := r.depth[ancestor]
		if d > r.depth[i] || d == r.depth[i] && ancestor != i || seen[d] == i+1 {
			r.parent[i] = -2
			return
		}
		seen[d] = i + 1
		if d == r.depth[i]-1 && r.parent[i] != -2 {
			r.parent[i] = ancestor
		}
	})
	if !ok {
		return false
	}
	for i, p := range r.parent {
		if p == -2 || (p == -1) != (r.depth[i] == 1) {
			return false
		}
	}
	return true
}

// Build in shallow-first order. Transpose the column steps in
// reverse order for the right input. No sorting by comparison.
func (r *twinAxis) steps(neg []bool, transpose bool) []twinStep {
	order := make([]int, len(r.rep))
	sizes := make([]int, len(r.rep)+1)
	for _, d := range r.depth {
		sizes[d]++
	}
	root := sizes[1]
	for i := 1; i < len(sizes); i++ {
		sizes[i] += sizes[i-1]
	}
	for i, d := range r.depth {
		sizes[d]--
		order[sizes[d]] = i
	}
	steps := make([]twinStep, 0, len(r.rep)-root+len(r.copies))
	for _, i := range order {
		p := r.parent[i]
		if p < 0 {
			continue
		}
		src := int32(r.rep[p] + 1)
		if neg[i] {
			src = -src
		}
		steps = append(steps, twinStep{int32(r.rep[i]), src})
	}
	steps = append(steps, r.copies...)
	if transpose {
		slices.Reverse(steps)
		for i, e := range steps {
			if e.src > 0 {
				steps[i] = twinStep{e.src - 1, e.dst + 1}
			} else {
				steps[i] = twinStep{-e.src - 1, -e.dst - 1}
			}
		}
	}
	return steps
}

// Compute connected components of the bipartite support graph.
// Whole copies (including negative copies) do not alter this count.
// Every nonzero witness in A needs a connecting path of operations.
func twinLower(a []int64, n int, r, c *twinAxis) int {
	return max(r.bound+c.bound, twinConnected(a, n, r, c))
}

func twinConnected(a []int64, n int, r, c *twinAxis) int {
	m, k := len(r.rep), len(c.rep)
	used := make([]bool, m+k)
	queue := make([]int, 0, m+k)
	components := 0
	for start := range m {
		if used[start] {
			continue
		}
		components++
		used[start] = true
		queue = append(queue[:0], start)
		for head := 0; head < len(queue); head++ {
			x := queue[head]
			if x < m {
				base := r.rep[x] * n
				for j, v := range c.rep {
					if !used[m+j] && a[base+v] != 0 {
						used[m+j] = true
						queue = append(queue, m+j)
					}
				}
			} else {
				off := c.rep[x-m]
				for i, v := range r.rep {
					if !used[i] && a[v*n+off] != 0 {
						used[i] = true
						queue = append(queue, i)
					}
				}
			}
		}
	}
	h := m + k + len(r.copies) + len(c.copies)
	return h + max(m, k) - components
}
