package factorgrid

import "fmt"

// MergeFrontierColumns chooses which right-hand columns can share a
// computation. Each mode computes the same complete dense product.
type MergeFrontierColumns uint8

const (
	// FrontierValues merges equal input pairs and then equal partial
	// products across every left class. Zero is implicit in each list.
	FrontierValues MergeFrontierColumns = iota
	// FrontierInputs only merges equal right input restrictions.
	FrontierInputs
	// FrontierPhysical keeps a separate column for each physical input.
	FrontierPhysical
)

// MergeFrontierOptions controls sparse propagation. Center, Difference
// and Shift are independent exact changes of representation.
type MergeFrontierOptions struct {
	Columns    MergeFrontierColumns
	Center     bool  // carry one mode per column at every node
	Difference bool  // reserve the first physical column as a reference
	Shift      int64 // subtract this from each left coefficient and restore
	// Zero selects the default. MaxWork counts cumulative work units,
	// not bytes or live storage. See MergeFrontierStats.Work.
	MaxOperations uint64 // default 2^24
	MaxWork       uint64 // default min(2^24, twoSideLimit)
}

// The two limits are independent. Both errors wrap ErrMergeLimit.
var (
	ErrFrontierOperations = fmt.Errorf("%w: frontier arithmetic", ErrMergeLimit)
	ErrFrontierWork       = fmt.Errorf("%w: frontier work", ErrMergeLimit)
)

// MergeFrontierStats separates ring operations from table traffic.
// These are counts for this application, excluding left compilation.
type MergeFrontierStats struct {
	InputCells, OutputCells, LeftClasses, ColumnVisits uint64
	LeafCells, Transfers                               uint64
	RightInputs, RightOutputs, Nonzeros, Cancelled     uint64

	Products, Meets                      uint64 // core products and two-sided sums
	BaseProducts, BaseAdds               uint64 // first column in Difference mode
	Differences, Restores                uint64
	ShiftSetup, ShiftAdds, ShiftProducts uint64
	CenterAdds, Recenters, OutputAdds    uint64
}

// Operations counts all executed scalar ring operations, including
// one product for a coefficient of -1.
func (s MergeFrontierStats) Operations() uint64 {
	return s.Products + s.Meets + s.BaseProducts + s.BaseAdds +
		s.Differences + s.Restores + s.ShiftSetup + s.ShiftAdds +
		s.ShiftProducts + s.CenterAdds + s.Recenters + s.OutputAdds
}

// Work charges the input and output, the left classes, one visit
// per physical working column per node, each leaf table cell, and
// each nonzero sent to a parent after both fan-outs. Operations is
// a separate counter. Work is a linear size bound, not a byte count.
func (s MergeFrontierStats) Work() uint64 {
	return s.InputCells + s.OutputCells + s.LeftClasses +
		s.ColumnVisits + s.LeafCells + s.Transfers
}

type frontierEntry struct {
	index int
	value int64
}

// A row is entries[offset[i]:offset[i+1]]. Missing entries are zero.
// If Center is set, base[j] is added to each value in table column j.
type frontierTable struct {
	id, offset []int
	q          int
	entries    []frontierEntry
	base       []int64
}

func (t *frontierTable) row(i int) []frontierEntry {
	return t.entries[t.offset[i]:t.offset[i+1]]
}

type frontierEval struct {
	p     *MergeTwoSide
	opt   MergeFrontierOptions
	stats MergeFrontierStats
	width int // width after optionally removing the first column
	x     []int64

	identity []int
	direct   frontierFan
	sums     []int64
	touched  []int
}

// Frontier computes y=A*x modulo 2^64 with a reusable left plan from
// CompileMergeTwoSide or MergeTree.TwoSide. x and y are row-major,
// with width columns, and may overlap. All input is consumed before
// writing y. Errors leave y unchanged and return zero statistics.
func (p *MergeTwoSide) Frontier(y, x []int64, width int, opt MergeFrontierOptions) (MergeFrontierStats, error) {
	if p == nil || p.d == 0 || width <= 0 || width > twoSideLimit/max(p.m, p.d) ||
		len(x) != p.d*width || len(y) != p.m*width || opt.Columns > FrontierPhysical ||
		opt.MaxWork > uint64(twoSideLimit) {
		return MergeFrontierStats{}, ErrShape
	}
	if opt.MaxWork == 0 {
		opt.MaxWork = uint64(min(1<<24, twoSideLimit))
	}
	if opt.MaxOperations == 0 {
		opt.MaxOperations = 1 << 24
	}
	v := frontierEval{p: p, opt: opt, width: width, x: x}
	if opt.Difference {
		v.width--
	}
	if err := v.reserve(len(y)); err != nil {
		return MergeFrontierStats{}, err
	}
	var first, shift []int64
	if opt.Difference {
		first = v.anchor(width)
		if v.width == 0 {
			for i, a := range p.roots {
				y[i] = first[a]
			}
			return v.stats, nil
		}
		v.difference(width)
	}
	if opt.Shift != 0 {
		shift = v.shiftSums()
	}
	root, err := v.propagate()
	if err != nil {
		return MergeFrontierStats{}, err
	}
	if err := v.write(y, width, root, first, shift); err != nil {
		return MergeFrontierStats{}, err
	}
	return v.stats, nil
}

// Reserve all data-independent costs before allocating scratch. The
// input-dependent leaf products, joins, modes and scattering of
// centered residuals are charged when their exact counts are known.
func (v *frontierEval) reserve(out int) error {
	s := &v.stats
	s.InputCells, s.OutputCells = uint64(len(v.x)), uint64(out)
	s.ColumnVisits = uint64(len(v.p.nodes)) * uint64(v.width)
	if s.Work()+uint64(len(v.p.nodes)) > v.opt.MaxWork {
		return ErrFrontierWork
	}
	for i := range v.p.nodes {
		n := &v.p.nodes[i]
		a := uint64(len(n.rows))
		s.LeftClasses += a
		if v.opt.Difference {
			if n.leaf >= 0 {
				s.BaseProducts += uint64(n.products)
			} else {
				s.BaseAdds += a
			}
		}
		if n.leaf >= 0 && v.opt.Shift != 0 && v.width != 0 {
			s.ShiftSetup += a
		}
	}
	if s.Work() > v.opt.MaxWork {
		return ErrFrontierWork
	}
	w := uint64(v.width)
	if v.opt.Difference {
		s.Differences, s.Restores = uint64(v.p.d)*w, uint64(v.p.m)*w
	}
	if v.opt.Shift != 0 {
		s.ShiftAdds = uint64(v.p.d-1+v.p.m) * w
		if v.opt.Shift != 1 {
			s.ShiftProducts = w
		}
	}
	if s.Operations() > v.opt.MaxOperations {
		return ErrFrontierOperations
	}
	return nil
}

func (v *frontierEval) anchor(width int) []int64 {
	t := make([][]int64, len(v.p.nodes))
	for i := len(t) - 1; i >= 0; i-- {
		n := &v.p.nodes[i]
		z := make([]int64, len(n.rows))
		if n.leaf >= 0 {
			x := v.x[n.leaf*width]
			for k, a := range n.rows {
				switch a.coefficient {
				case 0:
				case 1:
					z[k] = x
				default:
					z[k] = a.coefficient * x
				}
			}
		} else {
			for k, a := range n.rows {
				z[k] = t[n.l][a.x] + t[n.r][a.y]
			}
			t[n.l], t[n.r] = nil, nil
		}
		t[i] = z
	}
	return t[0]
}

func (v *frontierEval) difference(width int) {
	delta := make([]int64, v.p.d*v.width)
	for k := range v.p.d {
		x := v.x[k*width : (k+1)*width]
		for j := range v.width {
			delta[k*v.width+j] = x[j+1] - x[0]
		}
	}
	v.x = delta
}

func (v *frontierEval) shiftSums() []int64 {
	y := make([]int64, v.width)
	copy(y, v.x[:v.width])
	for k := 1; k < v.p.d; k++ {
		for j := range y {
			y[j] += v.x[k*v.width+j]
		}
	}
	if v.opt.Shift != 1 {
		for j := range y {
			y[j] *= v.opt.Shift
		}
	}
	return y
}
