package blockstar

import (
	"fmatrix/internal/mincut"
	"math"
	"slices"
	"unsafe"
)

// Rule controls how repeated patterns may be shared.
type Rule uint8

const (
	// Mixed minimizes the requested arithmetic cost over all assignments
	// to stars, including stars of degree one.
	Mixed Rule = iota
	RowsOnly
	ColsOnly
	Separate
	// PerKind picks the cheaper of row and column sharing per pattern.
	PerKind
	// Degree chooses the originally larger endpoint of each edge.
	Degree
	// Peel repeatedly selects a largest remaining star.
	Peel
)

// Options prices the two classes of scalar arithmetic. The default
// weights are 1 and 1. Unit signs and movement are free in this model.
type Options struct {
	Rule          Rule
	Multiply, Add uint32
}

type Stats struct {
	Blocks, Kinds, LeftEndpoints, RightEndpoints int
	RowStars, ColStars                           int
	KernelMultiplies, ScaleMultiplies, Additions uint64
	Cost                                         uint64
}

// Applications counts the pattern evaluations per right column.
func (s Stats) Applications() int { return s.RowStars + s.ColStars }

type endpoint struct{ kind, index, perm int }
type places struct{ l, r int }

// edgeCost excludes the one-off endpoint costs and the fixed output
// correction. Scaling the input costs Width operations, scaling the
// output costs Height. Unit signs do not need a general multiplication.
func edgeCost(g Grid, e Block, p Options) (uint64, uint64) {
	q := uint64(p.Add)
	if mag(e.Scale) != 1 {
		q += uint64(p.Multiply)
	}
	return q * uint64(g.Width), q * uint64(g.Height)
}

func (g Grid) assign(p Options, s *Stats) ([]int, int) {
	left, right := make(map[endpoint]int), make(map[endpoint]int)
	label := func(table map[endpoint]int, k endpoint) int {
		if z, ok := table[k]; ok {
			return z
		}
		z := len(table)
		table[k] = z
		return z
	}
	ends := make([]places, len(g.Blocks))
	for i, e := range g.Blocks {
		ends[i] = places{label(left, endpoint{e.Kind, e.Row, e.Output}), label(right, endpoint{e.Kind, e.Col, e.Input})}
	}
	u, v := len(left), len(right)
	s.LeftEndpoints, s.RightEndpoints = u, v
	switch p.Rule {
	case Degree, PerKind:
		return g.simple(p, u, v, ends), u + v
	case Peel:
		return peel(u, v, ends), u + v
	}
	var side []int
	if p.Rule == Mixed {
		h, w := uint64(g.Height), uint64(g.Width)
		cost := uint64(p.Multiply) * h * w
		a := cost + uint64(p.Add)*w*(h-1)
		b := cost + uint64(p.Add)*h*(w-1)
		flow := mincut.New(2 + u + v)
		for i := range u {
			flow.Add(0, i+2, a)
		}
		for j := range v {
			flow.Add(2+u+j, 1, b)
		}
		for i, lr := range ends {
			x, y := lr.l+2, lr.r+2+u
			flow.Add(x, y, math.MaxUint64)
			before, after := edgeCost(g, g.Blocks[i], p)
			// If the cheaper endpoint is not selected, the difference
			// must be paid. The common minimum never affects the cut.
			if before < after {
				flow.Add(x, 1, after-before)
			}
			if before > after {
				flow.Add(0, y, before-after)
			}
		}
		side = flow.Cut()
	}
	centres := make([]int, len(ends))
	for i, lr := range ends {
		x, y := lr.l, u+lr.r
		switch p.Rule {
		case Separate:
			centres[i] = i
		case RowsOnly:
			centres[i] = x
		case ColsOnly:
			centres[i] = y
		case Mixed:
			before, after := edgeCost(g, g.Blocks[i], p)
			if side[x+2] == 0 && (side[y+2] == 0 || before <= after) {
				centres[i] = x
			} else {
				centres[i] = y
			}
		}
	}
	if p.Rule == Separate {
		return centres, len(ends)
	}
	return centres, u + v
}

type position struct{ slot, perm int32 }
type leaf struct {
	position
	scale int64
	fresh bool
}
type job struct {
	position
	kind, end  int32
	row, fresh bool
}

// Matrix owns an immutable program, independent of the original Grid.
type Matrix struct {
	m, k, h, w      int
	full            bool
	table           []int64
	outputs, inputs []int32
	jobs            []job
	leaves          []leaf
}

// Compile validates all incidences and chooses a direction for each.
// General multiplication by a pattern entry is charged even when the
// entry happens to be zero or one. Separate uses one job per occurrence.
func (g Grid) Compile(p Options) (*Matrix, Stats, error) {
	if p.Rule > Peel {
		return nil, Stats{}, ErrShape
	}
	if err := g.check(); err != nil {
		return nil, Stats{}, err
	}
	if p.Multiply == 0 && p.Add == 0 {
		p.Multiply, p.Add = 1, 1
	}
	h, w := uint64(g.Height), uint64(g.Width)
	if len(g.Blocks) > 0 && uint64(len(g.Blocks)) > math.MaxUint64/4/(h*w)/(uint64(p.Multiply)+uint64(p.Add)) {
		return nil, Stats{}, ErrCost
	}
	s := Stats{Blocks: len(g.Blocks), Kinds: len(g.Patterns) / (g.Height * g.Width)}
	plan := &Matrix{m: g.Rows, k: g.Cols, h: g.Height, w: g.Width,
		table: slices.Clone(g.Patterns), outputs: slices.Clone(g.Outputs), inputs: slices.Clone(g.Inputs)}
	if s.Blocks == 0 {
		return plan, s, nil
	}
	centres, n := g.assign(p, &s)
	head, next := make([]int, n), make([]int, len(g.Blocks))
	jobs := 0
	for i := len(centres) - 1; i >= 0; i-- {
		x := centres[i]
		if head[x] == 0 {
			jobs++
		}
		next[i], head[x] = head[x], i+1
	}
	plan.jobs = make([]job, 0, jobs)
	plan.leaves = make([]leaf, 0, s.Blocks)
	seen := make(map[int]bool)
	write := func(row int) bool {
		if seen[row] {
			s.Additions += h
			return false
		}
		seen[row] = true
		return true
	}
	for x, first := range head {
		if first == 0 {
			continue
		}
		e := g.Blocks[first-1]
		q := job{kind: int32(e.Kind), row: x < s.LeftEndpoints}
		if p.Rule == Separate {
			q.row = w <= h
		}
		if q.row {
			q.position = position{int32(e.Row), int32(e.Output)}
			q.fresh = write(e.Row)
			s.RowStars++
		} else {
			q.position = position{int32(e.Col), int32(e.Input)}
			s.ColStars++
		}
		s.KernelMultiplies += h * w
		s.Additions += h * (w - 1)
		for at := first; at != 0; at = next[at-1] {
			b := g.Blocks[at-1]
			f := leaf{scale: b.Scale}
			if q.row {
				f.position = position{int32(b.Col), int32(b.Input)}
				f.fresh = at == first
				if !f.fresh {
					s.Additions += w
				}
				if mag(f.scale) != 1 {
					s.ScaleMultiplies += w
				}
			} else {
				f.position = position{int32(b.Row), int32(b.Output)}
				f.fresh = write(b.Row)
				if mag(f.scale) != 1 {
					s.ScaleMultiplies += h
				}
			}
			plan.leaves = append(plan.leaves, f)
		}
		q.end = int32(len(plan.leaves))
		plan.jobs = append(plan.jobs, q)
	}
	plan.full = len(seen) == g.Rows/g.Height
	s.Cost = (s.KernelMultiplies+s.ScaleMultiplies)*uint64(p.Multiply) + s.Additions*uint64(p.Add)
	return plan, s, nil
}

// RetainedBytes counts the descriptor and retained capacities. It
// excludes scratch, allocator rounding, the original Grid and I/O.
func (p *Matrix) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 8*uint64(cap(p.table)) +
		4*(uint64(cap(p.inputs))+uint64(cap(p.outputs))) +
		uint64(unsafe.Sizeof(leaf{}))*uint64(cap(p.leaves)) +
		uint64(unsafe.Sizeof(job{}))*uint64(cap(p.jobs))
}
