package orbit

// Index all physical rows or columns from zero. A virtual parent
// has index -1. The order is always parent before child.
type twinShape struct {
	parent   []int
	negative []bool
	order    []int
}

func twinStar(n int) twinShape {
	t := twinShape{make([]int, n), make([]bool, n), make([]int, n)}
	for i := range n {
		t.parent[i] = -1
		t.order[i] = i
	}
	return t
}

func (t twinShape) links() int {
	n := 0
	for _, p := range t.parent {
		if p >= 0 {
			n++
		}
	}
	return n
}

func (t twinShape) steps(transpose bool) []twinStep {
	steps := make([]twinStep, 0, t.links())
	for k := range t.order {
		pos := k
		if transpose {
			pos = len(t.order) - 1 - k
		}
		i := t.order[pos]
		p := t.parent[i]
		if p < 0 {
			continue
		}
		src, dst := p, i
		if transpose {
			src, dst = dst, src
		}
		src++
		if t.negative[i] {
			src = -src
		}
		steps = append(steps, twinStep{int32(dst), int32(src)})
	}
	return steps
}

func twinDelta(a []int64, b, j, q, stride int, neg bool) int64 {
	x := a[b+j*stride]
	if q >= 0 {
		y := a[b+q*stride]
		if neg {
			return x + y
		}
		return x - y
	}
	return x
}

func twinResidual(a []int64, n, i, j int, r, c twinShape) int64 {
	x := twinDelta(a, i*n, j, c.parent[j], 1, c.negative[j])
	if p := r.parent[i]; p >= 0 {
		y := twinDelta(a, p*n, j, c.parent[j], 1, c.negative[j])
		if r.negative[i] {
			return x + y
		}
		return x - y
	}
	return x
}

func twinTerms(a []int64, m, n int, r, c twinShape) int {
	k := 0
	for i := range m {
		for j := range n {
			if twinResidual(a, n, i, j, r, c) != 0 {
				k++
			}
		}
	}
	return k
}

func twinMaterialize(a []int64, m, n int, r, c twinShape, lower int) *TwinPlan {
	k := twinTerms(a, m, n, r, c)
	t := &TwinPlan{m: m, n: n, row: r.steps(false), col: c.steps(true), terms: make([]twinTerm, 0, k), bound: lower}
	for i := range m {
		for j := range n {
			if v := twinResidual(a, n, i, j, r, c); v != 0 {
				t.terms = append(t.terms, twinTerm{int32(i), int32(j), v})
			}
		}
	}
	return t
}
