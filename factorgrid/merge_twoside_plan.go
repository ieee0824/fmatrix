package factorgrid

// MergeTwoSideOptions selects controls for an exact experiment. By
// default merge equivalent partial products and choose the cheapest
// common cut. All four combinations of Raw and Full compute the same Y.
type MergeTwoSideOptions struct {
	Raw      bool // group only equal right input restrictions
	Full     bool // build all tables and read the root directly
	MaxCells int  // cumulative materialized cells, zero means 2^22
}

// MergeTwoSideStats counts executed scalar arithmetic, including
// tables built only to decide the cut. Assignment, indexing, sorting
// and equality tests are not arithmetic in this model.
type MergeTwoSideStats struct {
	Cuts, Tables, Cells int
	Blocked, Resumed    int // local stops, descendant tables built later

	Products, TableAdds uint64
	DiscardedAdds       uint64 // subset of TableAdds outside the chosen cut
	BaseAdds            uint64
	Differences         uint64
	Corrections         uint64
}

// Operations includes all table construction and the actual output.
func (s MergeTwoSideStats) Operations() uint64 {
	return s.Products + s.TableAdds + s.BaseAdds + s.Differences + s.Corrections
}

// SelectedOperations is the optimum in the selected cut model. It
// removes the work spent on tables discarded by this call.
func (s MergeTwoSideStats) SelectedOperations() uint64 {
	return s.Operations() - s.DiscardedAdds
}

type twoSideTable struct {
	in   twoSideIndex
	out  []int // physical column -> input class of a representative
	data []int64
	mode []int64

	price, spent, best uint64
	z, e               uint64
	pending, next      int // unfinished postorder queue, one-based
	cut, active        bool

	base       []twoSideValue
	head, link []int
}

type twoSideEval struct {
	p     *MergeTwoSide
	t     []twoSideTable
	x     []int64
	width int
	opt   MergeTwoSideOptions
	stats MergeTwoSideStats
}

// Evaluate computes y=A*x modulo 2^64 for row-major operands of shapes
// m by width and d by width. All input is read before any output is
// written, so overlapping operands are allowed. A call owns its scratch.
// An error returns zero stats and leaves y untouched. ErrMergeLimit
// means the cumulative table budget would have been exceeded.
func (p *MergeTwoSide) Evaluate(y, x []int64, width int, opt MergeTwoSideOptions) (MergeTwoSideStats, error) {
	if p == nil || p.d == 0 || width <= 0 || width > twoSideLimit/max(p.m, p.d) ||
		len(x) != p.d*width || len(y) != p.m*width || opt.MaxCells < 0 || opt.MaxCells > twoSideLimit {
		return MergeTwoSideStats{}, ErrShape
	}
	if opt.MaxCells == 0 {
		opt.MaxCells = 1 << 22
	}
	v := twoSideEval{p: p, t: make([]twoSideTable, len(p.nodes)), x: x, width: width, opt: opt}
	if !v.plan() {
		return MergeTwoSideStats{}, ErrMergeLimit
	}
	v.write(y)
	return v.stats, nil
}

// Only the class counts are needed to test a prospective table's
// arithmetic price. Cache this step if the table has to wait.
func (v *twoSideEval) prepare(i int) {
	t := &v.t[i]
	if t.in.id != nil {
		return
	}
	n := &v.p.nodes[i]
	t.in = twoSideClasses(v.width, func(j int) uint64 {
		if n.leaf >= 0 {
			return uint64(v.x[n.leaf*v.width+j])
		}
		return twoSidePair(v.t[n.l].out[j], v.t[n.r].out[j])
	})
	h := len(n.rows)
	if n.leaf >= 0 {
		h = n.products
	}
	t.price = uint64(h) * uint64(len(t.in.rep))
}

func (v *twoSideEval) materialize(i int) bool {
	n, t := &v.p.nodes[i], &v.t[i]
	q := len(t.in.rep)
	if q > (v.opt.MaxCells-v.stats.Cells)/len(n.rows) {
		return false
	}
	t.data = make([]int64, len(n.rows)*q)
	v.stats.Cells += len(t.data)
	v.stats.Tables++
	if n.leaf >= 0 {
		v.stats.Products += t.price
		x := v.x[n.leaf*v.width : (n.leaf+1)*v.width]
		for k, a := range n.rows {
			row := t.data[k*q : (k+1)*q]
			switch a.coefficient {
			case 0:
				continue
			case 1:
				for j, rep := range t.in.rep {
					row[j] = x[rep]
				}
			default:
				for j, rep := range t.in.rep {
					row[j] = a.coefficient * x[rep]
				}
			}
		}
	} else {
		v.stats.TableAdds += t.price
		l, r := &v.t[n.l], &v.t[n.r]
		ql, qr := len(l.in.rep), len(r.in.rep)
		for k, a := range n.rows {
			row := t.data[k*q : (k+1)*q]
			x, y := l.data[a.x*ql:], r.data[a.y*qr:]
			for j, rep := range t.in.rep {
				row[j] = x[l.out[rep]] + y[r.out[rep]]
			}
		}
	}
	if i != 0 {
		v.classify(i)
	}
	return true
}

func twoSideOrder(row []int64) []int {
	return linearOrder(len(row), func(i int) uint64 { return uint64(row[i]) })
}

// Scan value runs in each table row. The weighted mode is over physical
// columns. Refine the column partition by (old class, current value);
// each new representative is itself an original table column.
func (v *twoSideEval) classify(i int) {
	n, t := &v.p.nodes[i], &v.t[i]
	t.out = t.in.id
	q := len(t.in.rep)
	if q == 1 {
		t.mode = t.data
		return
	}
	if !v.opt.Full {
		t.mode = make([]int64, len(n.rows))
	}
	refine := !v.opt.Raw
	var id, tag, first []int
	if refine {
		id, tag, first = make([]int, q), make([]int, q), make([]int, q)
	}
	for k, a := range n.rows {
		if !refine && v.opt.Full {
			return
		}
		row := t.data[k*q : (k+1)*q]
		order := twoSideOrder(row)
		clear(tag)
		largest, groups := 0, 0
		for start := 0; start < q; {
			value, weight, end := row[order[start]], 0, start
			for end < q && row[order[end]] == value {
				j := order[end]
				weight += t.in.freq[j]
				if refine {
					old := id[j]
					if tag[old] != start+1 {
						tag[old], first[old] = start+1, j
						groups++
					}
					id[j] = first[old]
				}
				end++
			}
			if !v.opt.Full {
				if weight > largest {
					largest, t.mode[k] = weight, value
				}
				if start > 0 {
					t.e++
				}
			}
			start = end
		}
		if !v.opt.Full {
			t.z += uint64(a.frequency) * uint64(v.width-largest)
		}
		if groups == q {
			refine = false
		}
	}
	if refine {
		t.out = make([]int, v.width)
		for j, b := range t.in.id {
			t.out[j] = id[b]
		}
	}
}

func (v *twoSideEval) plan() bool {
	for i := len(v.t) - 1; i >= 0; i-- {
		n, t := &v.p.nodes[i], &v.t[i]
		if n.leaf >= 0 || v.opt.Full {
			v.prepare(i)
			if !v.materialize(i) {
				return false
			}
			t.spent = t.price
			if n.leaf < 0 {
				t.spent += v.t[n.l].spent + v.t[n.r].spent
			}
			t.best, t.cut = t.spent+t.z+t.e, true
			continue
		}
		l, r := &v.t[n.l], &v.t[n.r]
		t.best = l.best + r.best + uint64(len(n.rows))
		t.spent = l.spent + r.spent

		// Each nonempty child queue ends at the child itself. Link
		// the unfinished portions without copying or walking them.
		head := i + 1
		if r.pending != 0 {
			r.next, head = head, r.pending
		}
		if l.pending != 0 {
			l.next, head = head, l.pending
		}
		for head != 0 {
			j := head - 1
			u := &v.t[j]
			v.prepare(j)
			if u.price > t.best-t.spent {
				v.stats.Blocked++
				break
			}
			if !v.materialize(j) {
				return false
			}
			if j != i {
				v.stats.Resumed++
			}
			t.spent += u.price
			head = u.next
		}
		t.pending = head
		if head == 0 && t.spent+t.z+t.e <= t.best {
			t.best, t.cut = t.spent+t.z+t.e, true
		}
	}
	return true
}
