package blockstar

import (
	"math"
	"slices"
	"unsafe"
)

// Staged is an immutable compiled program. Per-call column intermediates
// are held in workspace, and a single pair of buffers visits row groups.
type Staged struct {
	m, k, h, w      int
	work, peak      int
	chains          []Chain
	inputs, outputs []int32
	cols            []front
	rows            []back
	links           []arrival
	full            bool
}
type front struct {
	position
	kind, upto, start int
}
type back struct {
	position
	kind, start, end int
	fresh            bool
}
type arrival struct {
	position
	layer, offset int
	scale         int64
}

// CompileStages validates all factorizations over the integers and
// owns a copy of each coefficient table and signed map used at runtime.
func (g Grid) CompileStages(f []Chain, o StageOptions) (*Staged, StagePlan, error) {
	dims := make([][]int, len(f))
	for i, q := range f {
		dims[i] = q.Widths
	}
	s, err := g.PlanStages(dims, o)
	if err != nil {
		return nil, StagePlan{}, err
	}
	p := &Staged{m: g.Rows, k: g.Cols, h: g.Height, w: g.Width, chains: make([]Chain, len(f)), inputs: slices.Clone(g.Inputs), outputs: slices.Clone(g.Outputs)}
	b := g.Height * g.Width
	for i, q := range f {
		if !q.check(g.Patterns[i*b:][:b]) {
			return nil, StagePlan{}, ErrShape
		}
		a := Chain{make([]int, len(q.Widths)), make([][]int64, len(q.Factors))}
		copy(a.Widths, q.Widths)
		for j, v := range q.Factors {
			a.Factors[j] = slices.Clone(v)
		}
		p.chains[i] = a
	}
	if len(g.Blocks) == 0 {
		return p, s, nil
	}
	cols, rows := map[endpoint]int{}, map[endpoint]int{}
	seen := map[int]bool{}
	var targets [][]int
	for id, e := range g.Blocks {
		i, j := endpoint{e.Kind, e.Col, e.Input}, endpoint{e.Kind, e.Row, e.Output}
		if s.Boundary[id] > 0 {
			c, ok := cols[i]
			if !ok {
				c = len(p.cols)
				p.cols = append(p.cols, front{position: position{int32(e.Col), int32(e.Input)}, kind: e.Kind})
				cols[i] = c
			}
			p.cols[c].upto = max(p.cols[c].upto, s.Boundary[id])
		}
		r, ok := rows[j]
		if !ok {
			r = len(p.rows)
			p.rows = append(p.rows, back{position: position{int32(e.Row), int32(e.Output)}, kind: e.Kind, fresh: !seen[e.Row]})
			rows[j] = r
			seen[e.Row] = true
			targets = append(targets, nil)
			for _, d := range dims[e.Kind] {
				p.peak = max(p.peak, d)
			}
		}
		targets[r] = append(targets[r], id)
	}
	p.full = len(seen) == g.Rows/g.Height
	if p.peak > math.MaxInt/2 {
		return nil, StagePlan{}, ErrShape
	}
	p.work = 2 * p.peak
	offsets := make([][]int, len(p.cols))
	for i, t := range p.cols {
		p.cols[i].start = p.work
		offsets[i] = make([]int, t.upto+1)
		for j := 1; j <= t.upto; j++ {
			w := dims[t.kind][j]
			if w > math.MaxInt-p.work {
				return nil, StagePlan{}, ErrShape
			}
			offsets[i][j] = p.work
			p.work += w
		}
	}
	p.links = make([]arrival, 0, len(g.Blocks))
	for i, ids := range targets {
		slices.SortStableFunc(ids, func(a, b int) int { return s.Boundary[a] - s.Boundary[b] })
		p.rows[i].start = len(p.links)
		for _, id := range ids {
			e := g.Blocks[id]
			h := s.Boundary[id]
			l := arrival{position: position{int32(e.Col), int32(e.Input)}, layer: h, scale: e.Scale}
			if h > 0 {
				l.offset = offsets[cols[endpoint{e.Kind, e.Col, e.Input}]][h]
			}
			p.links = append(p.links, l)
		}
		p.rows[i].end = len(p.links)
	}
	return p, s, nil
}

// WorkLen returns int64 elements for a tile with n columns. WorkLen(1)
// is sufficient for an arbitrary right width. -1 indicates invalid size.
func (p *Staged) WorkLen(n int) int {
	if p == nil || p.k <= 0 || n <= 0 || p.work > math.MaxInt/n {
		return -1
	}
	return p.work * n
}
func stageBytes[T any](x []T) uint64 {
	var z T
	return uint64(cap(x)) * uint64(unsafe.Sizeof(z))
}

// RetainedBytes includes the program and backing arrays, excluding
// caller storage and the returned statistics and boundary slice.
func (p *Staged) RetainedBytes() uint64 {
	n := uint64(unsafe.Sizeof(*p)) + stageBytes(p.chains) + stageBytes(p.inputs) + stageBytes(p.outputs) + stageBytes(p.rows) + stageBytes(p.cols) + stageBytes(p.links)
	for _, f := range p.chains {
		n += stageBytes(f.Widths) + stageBytes(f.Factors)
		for _, v := range f.Factors {
			n += stageBytes(v)
		}
	}
	return n
}
