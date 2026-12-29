package hierarchy

import (
	"errors"
	"slices"
)

// ErrStructure indicates that the old partitions do not support the
// new values with integral transfers and the required sparse residuals.
var ErrStructure = errors.New("hierarchy: incompatible fixed partition")

// Refit reuses ONLY the index layout and depths of this program.
// Coefficients, correction supports and scales are recovered from a
// and all entries are checked again. It never searches for a different
// layout or silently replaces a failed split by a dense leaf.
func (p *Matrix) Refit(a []int64) (*Matrix, error) {
	if p == nil || p.n <= 0 || len(a) != p.n*p.n {
		return nil, ErrShape
	}
	if p.split != nil {
		for _, x := range a {
			if x <= 0 {
				return nil, ErrStructure
			}
		}
	}
	child, ok := p.refit(a, false)
	if !ok {
		return nil, ErrStructure
	}
	return &child, nil
}

func (p *Matrix) refit(a []int64, owned bool) (Matrix, bool) {
	src := p.split
	if src == nil {
		if !owned {
			a = slices.Clone(a)
		}
		return Matrix{n: p.n, dense: a}, true
	}
	z := &branches{b: src.b, rows: src.rows, cols: src.cols}
	v := view{a, p.n, false}
	if v.validate(z, z.b) == nil {
		return Matrix{}, false
	}
	for side := range 2 {
		for g := range 2 {
			prev, line := &src.lines[side][g], &z.lines[side][g]
			for i, child := range prev.children {
				m, ok := child.refit(line.children[i].dense, true)
				if !ok {
					return Matrix{}, false
				}
				line.children[i] = m
			}
			if prev.full != nil {
				line.materialize(z.b)
			}
		}
	}
	return Matrix{n: p.n, work: p.work, split: z}, true
}
