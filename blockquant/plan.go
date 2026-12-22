package blockquant

import (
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
}

func prepare(x []float32, m, k, minimum int, fit Fit) (*problem, error) {
	if m < 1 || k < 1 || k > 1<<19 || m > math.MaxInt32/k || len(x) != m*k || minimum < 16 || minimum > 1<<19 || minimum&(minimum-1) != 0 {
		return nil, lowbit.ErrShape
	}
	if fit != MaxAbs && fit != LeastSquares {
		return nil, lowbit.ErrScale
	}
	for _, v := range x {
		if !(v >= -math.MaxFloat32 && v <= math.MaxFloat32) {
			return nil, lowbit.ErrValue
		}
	}
	p := &problem{x: x, m: m, k: k, minimum: minimum, fit: fit}
	if fit == LeastSquares {
		p.work = make([]float32, k)
	}
	return p, nil
}

func (p *problem) interval(row, start, w int) (lowbit.Segment, float64) {
	out := lowbit.Segment{Width: w}
	var err2 float64
	n := min(p.k-start, w)
	for r := range min(8, p.m-row) {
		off := (row+r)*p.k + start
		s, e := fitScale(p.x[off:off+n], p.fit, p.work)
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

// Frontier evaluates the interval costs and builds the cost tables once
// for a list of budgets. Each returned plan owns its digits and intervals.
// Results have the same order as budgets.
func Frontier(x []float32, m, k, minimum int, budgets []int, fit Fit) ([]*Plan, error) {
	p, err := prepare(x, m, k, minimum, fit)
	if err != nil {
		return nil, err
	}
	strips := (m-1)/8 + 1
	if len(budgets) == 0 {
		return nil, lowbit.ErrShape
	}
	maximum := strips * ((k-1)/minimum + 1)
	for _, budget := range budgets {
		if budget < strips {
			return nil, lowbit.ErrShape
		}
		p.extra = max(p.extra, min(budget, maximum)-strips)
	}
	w := max(minimum, 1<<bits.Len(uint(k-1)))
	root := p.forest(0, strips, w)
	out := make([]*Plan, len(budgets))
	for j, budget := range budgets {
		best := 0
		for i, v := range root.err2[:min(len(root.err2), budget-strips+1)] {
			if v < root.err2[best] {
				best = i
			}
		}
		count := root.first + best
		segments := root.appendTo(make([]lowbit.Segment, 0, count), count)
		out[j] = p.encode(segments)
	}
	return out, nil
}
