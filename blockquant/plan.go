package blockquant

import (
	"errors"
	"fmatrix/lowbit"
	"math"
	"math/bits"
)

// Plan is an offline, inspectable result. Keep just Pack's result for
// repeated use. SquaredError is the sum of (w-scale*digit)^2 in FP64.
type Plan struct {
	Rows, Cols   int
	Digits       []int8
	Segments     []lowbit.Segment
	SquaredError float64
}

// Pack embeds the interval sizes in the signs of the group scales.
// The resulting matrix retains neither the plan nor the FP32 input.
func (p *Plan) Pack() (*lowbit.SegmentedLeft, error) {
	return lowbit.PackSegments(p.Digits, p.Rows, p.Cols, p.Segments)
}

type problem struct {
	x                    []float32
	m, k, minimum, extra int
	fit                  Fit
	work                 []float32
	sums                 []float64
	ordered              []float32
}

func prepare(x []float32, m, k, minimum int, fit Fit) (*problem, error) {
	if m < 1 || k < 1 || k > 1<<19 || m > math.MaxInt32/k || len(x) != m*k || minimum < 16 || minimum > 1<<19 || minimum&(minimum-1) != 0 {
		return nil, lowbit.ErrShape
	}
	if fit != MaxAbs && fit != LeastSquares && fit != Chord {
		return nil, lowbit.ErrScale
	}
	for _, v := range x {
		if !(v >= -math.MaxFloat32 && v <= math.MaxFloat32) {
			return nil, lowbit.ErrValue
		}
	}
	p := &problem{x: x, m: m, k: k, minimum: minimum, fit: fit}
	if fit != MaxAbs {
		p.work = make([]float32, k)
	}
	if fit == Chord {
		p.sums = make([]float64, k+1)
	}
	return p, nil
}

func (p *problem) interval(row, start, w int) (lowbit.Segment, float64) {
	out := lowbit.Segment{Width: w}
	var err2 float64
	n := min(p.k-start, w)
	for r := range min(8, p.m-row) {
		off := (row+r)*p.k + start
		s, e := fitWithSums(p.x[off:off+n], p.fit, p.work, p.sums)
		out.Scale[r] = s
		err2 += e
	}
	return out, err2
}

func (p *problem) encode(segments []lowbit.Segment) *Plan {
	out := &Plan{Rows: p.m, Cols: p.k, Segments: segments, Digits: make([]int8, len(p.x))}
	row, start := 0, 0
	for _, seg := range segments {
		n := min(seg.Width, p.k-start)
		for r := range min(8, p.m-row) {
			off := (row+r)*p.k + start
			s := seg.Scale[r]
			for j, x := range p.x[off : off+n] {
				code := digit(x, s, p.fit)
				out.Digits[off+j] = code
				d := float64(x) - float64(code)*float64(s)
				out.SquaredError += d * d
			}
		}
		start += n
		if start == p.k {
			row += 8
			start = 0
		}
	}
	return out
}

// Uniform quantizes all row strips with a common power-of-two width.
// Intervals are clipped at row ends. Widths must be between 16 and
// 524288. The input is finite and row-major, with at most 524288 columns.
func Uniform(x []float32, m, k, width int, fit Fit) (*Plan, error) {
	p, err := prepare(x, m, k, width, fit)
	if err != nil {
		return nil, err
	}
	segments := make([]lowbit.Segment, 0, ((m-1)/8+1)*((k-1)/width+1))
	for i := 0; i < m; i += 8 {
		for t := 0; t < k; t += width {
			g, _ := p.interval(i, t, width)
			segments = append(segments, g)
		}
	}
	return p.encode(segments), nil
}

// Partition minimizes the sum of the fitted squared errors over dyadic
// cuts with at most budget intervals across ALL eight-row strips. A
// node begins on a multiple of its width and can be split in half
// down to minimum. Widths must be powers of two in [16,524288], and
// the number of columns must be at most 524288. A partial strip costs
// a full eight scales. Use ceil(m/8)*ceil(k/g) to match Uniform(...,g).
// No product vectors enter the optimization.
func Partition(x []float32, m, k, minimum, budget int, fit Fit) (*Plan, error) {
	plans, err := Frontier(x, m, k, minimum, []int{budget}, fit)
	if err != nil {
		return nil, err
	}
	return plans[0], nil
}

// Analysis holds the cuts up to a total limit. It shares the input
// during offline optimization. Do not modify x until the last query.
// The resulting Plan and packed operator do not reference the analysis.
type Analysis struct {
	p     *problem
	root  *node
	limit int
}

// Analyze fits each interval once and builds the table shared by
// both storage-constrained and error-constrained queries.
func Analyze(x []float32, m, k, minimum, limit int, fit Fit) (*Analysis, error) {
	return analyze(x, m, k, minimum, limit, fit, true)
}

func analyze(x []float32, m, k, minimum, limit int, fit Fit, merge bool) (*Analysis, error) {
	p, err := prepare(x, m, k, minimum, fit)
	if err != nil {
		return nil, err
	}
	strips := (m-1)/8 + 1
	if limit < strips {
		return nil, lowbit.ErrShape
	}
	p.extra = min(limit, strips*((k-1)/minimum+1)) - strips
	if merge && fit == Chord && k > minimum && p.extra > 0 {
		p.ordered = make([]float32, min(8, m)*k)
	}
	w := max(minimum, 1<<bits.Len(uint(k-1)))
	root := p.forest(0, strips, w)
	p.work = nil
	p.sums = nil
	p.ordered = nil
	return &Analysis{p, root, limit}, nil
}

func (a *Analysis) plan(i int) *Plan {
	n := a.root.first + i
	segments := a.root.appendTo(make([]lowbit.Segment, 0, n), n)
	return a.p.encode(segments)
}

// AtMost minimizes squared error among all fitted cuts within budget.
func (a *Analysis) AtMost(budget int) (*Plan, error) {
	if budget < a.root.first || budget > a.limit {
		return nil, lowbit.ErrShape
	}
	best := 0
	for i, v := range a.root.err2[:min(len(a.root.err2), budget-a.root.first+1)] {
		if v < a.root.err2[best] {
			best = i
		}
	}
	return a.plan(best), nil
}

var ErrUnattainable = errors.New("blockquant: no fitted cut meets the squared error target")

// Within finds the smallest interval count meeting a bound on the
// total squared error. The bound is checked on the actual encoded
// digits with the same summation order as Plan.SquaredError.
func (a *Analysis) Within(maxSquaredError float64) (*Plan, error) {
	if !(maxSquaredError >= 0 && maxSquaredError <= math.MaxFloat64) {
		return nil, ErrUnattainable
	}
	// Summing nonnegative squared residuals in two different trees
	// has a small relative rounding envelope. Recheck near the edge.
	rel := 8 * float64(len(a.p.x)) / (1 << 53)
	for i, cost := range a.root.err2 {
		if cost > maxSquaredError*(1+rel) {
			continue
		}
		p := a.plan(i)
		if p.SquaredError <= maxSquaredError {
			return p, nil
		}
	}
	return nil, ErrUnattainable
}

// Frontier evaluates the interval costs and builds the cost tables once
// for a list of budgets. Each returned plan owns its digits and intervals.
// Results have the same order as budgets.
func Frontier(x []float32, m, k, minimum int, budgets []int, fit Fit) ([]*Plan, error) {
	if len(budgets) == 0 {
		return nil, lowbit.ErrShape
	}
	limit := 0
	for _, v := range budgets {
		limit = max(limit, v)
	}
	a, err := Analyze(x, m, k, minimum, limit, fit)
	if err != nil {
		return nil, err
	}
	out := make([]*Plan, len(budgets))
	for j, b := range budgets {
		out[j], err = a.AtMost(b)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
