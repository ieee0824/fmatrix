package factorgrid

// The two physical maps use one common numbering. rr[0]=0, and
// cc[0] is the column that is paired with the first row. count is
// the size of each minimum set AFTER collapsing proportional copies.
type pairing struct {
	row, col, rr, cc, count []int
	low                     []fraction
}

// Suppose a positive kernel obeys K(i,i)=1, K(i,j)K(j,i)>1 off
// the diagonal and K(i,k)<=K(i,j)K(j,k). Fix reference row o.
// The minimizing columns of K(x,y)/K(o,y) include x. If they
// include a different y, the set for y is a strict subset. Positive
// endpoint scales and unequal copy multiplicities preserve this
// property. Thus every column is owned by the row with the smallest
// incident minimum set. This only proposes a pairing. The caller
// must check every cell against the specific kernel it reconstructs.
func (v view) pairMetric() (pairing, bool) {
	owner := make([]int, v.cols)
	count := make([]int, v.rows)
	low := make([]fraction, v.rows)
	list := make([]int, 0, v.cols)
	for i := range v.rows {
		list = list[:0]
		a := v.ratio(i, 0)
		for j := range v.cols {
			q := v.ratio(i, j)
			switch q.cmp(a) {
			case -1:
				a = q
				list = append(list[:0], j)
			case 0:
				list = append(list, j)
			}
		}
		count[i], low[i] = len(list), a
		for _, j := range list {
			if count[i] < count[owner[j]] {
				owner[j] = i
			}
		}
	}

	// Use one-based numbers here so that zero denotes an unmatched row.
	label := make([]int, v.rows)
	for _, i := range owner {
		label[i] = 1
	}
	if label[0] == 0 {
		return pairing{}, false
	}
	var p pairing
	for i, n := range label {
		if n != 0 {
			p.rr = append(p.rr, i)
			p.low = append(p.low, low[i])
			label[i] = len(p.rr)
		}
	}
	size := len(p.rr)
	p.count = make([]int, size)
	p.cc = make([]int, size)
	p.col = owner
	for j := v.cols - 1; j >= 0; j-- {
		id := label[owner[j]] - 1
		p.col[j], p.cc[id] = id, j
	}
	p.row = make([]int, v.rows)
	for i := range v.rows {
		id, degree := -1, 0
		for y, j := range p.cc {
			if v.ratio(i, j).cmp(low[i]) != 0 {
				continue
			}
			degree++
			// Among all minimum positions exactly one logical
			// column has an owner with the same physical count.
			if count[p.rr[y]] == count[i] {
				if id != -1 {
					return pairing{}, false
				}
				id = y
			}
		}
		if id < 0 || label[i] != 0 && id != label[i]-1 {
			return pairing{}, false
		}
		if label[i] != 0 {
			p.count[id] = degree
		}
		p.row[i] = id
	}
	return p, true
}
