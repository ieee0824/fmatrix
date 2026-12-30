package factorgrid

// Cuts 1..d-1 and a sentinel d. K is the number of budgets, starting
// at zero. Limits are sorted and cost one unit each when r > limit.
// The tree stores only E(k,r)+g(l,k,r), never the left-child charge.
// O(d*K) storage, O(K log(d+1)) per edit or prefix, O(log(d+1)) per close.
type thresholdTree struct {
	d, k        int
	node        []thresholdNode
	base        []int
	buf, answer []thresholdReach
	tags        []thresholdLimit
}

type thresholdReach struct{ end, cut int }
type thresholdLimit struct{ end, id int }

type thresholdNode struct {
	far  []thresholdReach // maximum reachable endpoint per budget and a witness
	own  []thresholdLimit // smallest K limits common to this whole node
	last int              // last internal endpoint unreachable at budget zero
}

// Both d and K must be positive. The caller budgets the products d*K.
func newThresholdTree(d, K int) *thresholdTree {
	q := &thresholdTree{
		d: d, k: K, node: make([]thresholdNode, 2*d-1), base: make([]int, d*K),
		buf: make([]thresholdReach, K), answer: make([]thresholdReach, K),
		tags: make([]thresholdLimit, K),
	}
	t := len(q.node) * K
	far, own := make([]thresholdReach, t), make([]thresholdLimit, t)
	var build func(int, int, int)
	build = func(i, a, b int) {
		p, j := &q.node[i], i*K
		p.far, p.own, p.last = far[j:j+K], own[j:j:j+K], b
		for x := range K {
			p.far[x] = thresholdReach{b, b} // initially inactive
		}
		if a == b {
			for x := range K {
				q.base[(a-1)*K+x] = a
			}
			return
		}
		m := a + (b-a)/2
		build(i+1, a, m)
		build(i+2*(m-a+1), m+1, b)
	}
	build(0, 1, d)
	return q
}

// Install the K right-child frontiers F_b(k). The input may be reused.
func (q *thresholdTree) activate(k int, limit []int) {
	copy(q.base[(k-1)*q.k:k*q.k], limit)
	q.edit(0, 1, q.d, k, k, 0, nil)
}

// The closed range [lo,hi] is fixed for each ID. Its limits are >= hi,
// padded with d, and may only decrease at each rank across calls.
// Equal values are separate charges. The input may be reused.
func (q *thresholdTree) setPair(lo, hi, id int, limit []int) {
	for len(limit) > 0 && limit[len(limit)-1] == q.d {
		limit = limit[:len(limit)-1]
	}
	if len(limit) != 0 {
		q.edit(0, 1, q.d, lo, hi, id, limit)
	}
}

// Previously discarded entries of other IDs cannot re-enter the first K.
func (q *thresholdTree) replace(p *thresholdNode, id int, limit []int) {
	a, dst := p.own, q.tags[:0]
	for i, j := 0, 0; len(dst) < q.k; {
		for i < len(a) && a[i].id == id {
			i++
		}
		if i == len(a) && j == len(limit) {
			break
		}
		if j < len(limit) && (i == len(a) || limit[j] < a[i].end ||
			limit[j] == a[i].end && id < a[i].id) {
			dst = append(dst, thresholdLimit{limit[j], id})
			j++
		} else {
			dst = append(dst, a[i])
			i++
		}
	}
	p.own = append(p.own[:0], dst...)
}

// At output budget i+j, cut x[i].cut reaches at least the smaller
// of the two next limits, using <= i local and <= j common charges.
func (q *thresholdTree) include(x []thresholdReach, t []thresholdLimit) {
	if len(t) == 0 {
		return
	}
	i, j := 0, 0
	for b := range x {
		y := x[i]
		if j < len(t) && t[j].end < y.end {
			y.end = t[j].end
			j++
		} else {
			i++
		}
		q.buf[b] = y
	}
	copy(x, q.buf)
}

func thresholdMax(x, y []thresholdReach) {
	for p, v := range y {
		if v.end > x[p].end {
			x[p] = v
		}
	}
}

func (q *thresholdTree) edit(i, a, b, lo, hi, id int, limit []int) {
	p := &q.node[i]
	m := a + (b-a)/2
	right := i + 2*(m-a+1)
	if lo <= a && b <= hi {
		if limit != nil {
			q.replace(p, id, limit)
		}
	} else {
		if lo <= m {
			q.edit(i+1, a, m, lo, hi, id, limit)
		}
		if hi > m {
			q.edit(right, m+1, b, lo, hi, id, limit)
		}
	}
	if a == b {
		for j := range q.k {
			p.far[j] = thresholdReach{q.base[(a-1)*q.k+j], a}
		}
	} else {
		x, y := &q.node[i+1], &q.node[right]
		copy(p.far, x.far)
		thresholdMax(p.far, y.far)
		p.last = x.last
		if y.last > x.far[0].end {
			p.last = y.last
		}
	}
	// No own or ancestor limit can charge an endpoint <= b.
	q.include(p.far, p.own)
}

// prefix returns maxima over [1,f] for all budgets (1 <= f <= d).
// Its result is scratch, valid until the next prefix call.
func (q *thresholdTree) prefix(f int) []thresholdReach {
	q.collect(0, 1, q.d, f)
	return q.answer
}

func (q *thresholdTree) collect(i, a, b, f int) {
	p := &q.node[i]
	if f == b {
		copy(q.answer, p.far)
		return
	}
	m := a + (b-a)/2
	if f <= m {
		q.collect(i+1, a, m, f)
	} else {
		q.collect(i+2*(m-a+1), m+1, b, f)
		thresholdMax(q.answer, q.node[i+1].far)
	}
	// A partial prefix can legitimately end before b.
	q.include(q.answer, p.own)
}

// close extends the already reached prefix through zero-cost right
// children and zero-cost roots. Cuts before the active suffix are inert.
func (q *thresholdTree) close(z int) int {
	if q.node[0].last <= z {
		return q.d
	}
	i, a, b := 0, 1, q.d
	for a < b {
		m := a + (b-a)/2
		p := &q.node[i+1]
		if p.last > z {
			i, b = i+1, m
		} else {
			z = max(z, p.far[0].end)
			i, a = i+2*(m-a+1), m+1
		}
	}
	return a - 1
}
