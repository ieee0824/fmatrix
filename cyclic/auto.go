package cyclic

import "math/bits"

// Without a sweep, compare the two remaining methods directly. One
// pass of the reflected Euclidean recursion gives D <= bitlen(d).
// Choose the walk iff 2*C <= 3*U*V*D. Subtract per level, since the
// full product may overflow even though 2*C and 3*U*V both fit.
func preferWalk(cost, pairs uint64, d, a uint32) bool {
	remaining, tick := 2*cost, 3*pairs
	for remaining > tick {
		a = min(a, d-a)
		if a <= 1 {
			return false
		}
		d, a = a, d%a
		remaining -= tick
	}
	return true
}

// Select among the three products using only lengths, periods and the
// relative step. The constants come from fixed ARM instruction traces.
// Correctness is independent of the choice. With sufficient space,
// restrict both alternate methods to O((1+U+V)*(1+log d)) work.
func selectRuns(x, y *runSignal, u, v []Run, z runAxes, work []RunEvent, original bool) int64 {
	if z.d == 1 {
		return x.total * y.total * int64(z.h)
	}
	p := uint64(len(u)) * uint64(len(v))
	r := uint64(1 + len(u) + len(v))
	fits := uint64(len(work)) >= 2*r
	if x.period == y.period {
		if z.a == 1 || z.a == z.d-1 {
			return ordered(x, y, u, v, z)
		}
		w := sharedStride(z.d, z.a, len(u)+1, len(v)+1)
		var use bool
		if fits || original {
			h := uint64((3*bits.Len32(z.d) + 3) / 4)
			use = w.cost <= h*min(r, 2*p)
		} else {
			use = preferWalk(w.cost, p, z.d, z.a)
		}
		if use {
			return walkCycles(x, y, u, v, z, w)
		}
	}
	if 4*p <= 5*r || !fits {
		return rectangles(x, y, u, v, z, rectangle)
	}
	return batchRuns(x, y, u, v, z, work)
}

func (p RunPlan) autoRow(dst []int64, i int, work []RunEvent, original bool) {
	x := &p.a.items[i]
	u := p.a.cuts[x.lo:x.hi]
	for j := range p.b.items {
		y := &p.b.items[j]
		dst[j] = selectRuns(x, y, u, p.b.cuts[y.lo:y.hi], axes(x, y, p.a.k), work, original)
	}
}

// MulAuto chooses a traversal, pair counts or a batched sweep per
// output. Any amount of workspace, including nil, is valid. WorkLen
// records permit all options. A smaller buffer can force a quadratic
// pair scan on some entries. Dispatch is heuristic, not a time bound
// relative to a specific processor or a dense implementation.
func (p RunPlan) MulAuto(dst []int64, work []RunEvent) error {
	return p.multiplyAuto(dst, work, false)
}

func (p RunPlan) multiplyAuto(dst []int64, work []RunEvent, original bool) error {
	m, _, n := p.Dims()
	if n == 0 || len(dst)/n != m || len(dst)%n != 0 {
		return ErrShape
	}
	for i := range m {
		p.autoRow(dst[i*n:(i+1)*n], i, work, original)
	}
	return nil
}

// VisitAuto uses the same selection and workspace policy as MulAuto.
// It reuses the first n elements of row. The callback must not retain
// the slice, and its first error stops the traversal.
func (p RunPlan) VisitAuto(row []int64, work []RunEvent, emit func(int, []int64) error) error {
	m, _, n := p.Dims()
	if n == 0 || len(row) < n || emit == nil {
		return ErrShape
	}
	row = row[:n:n]
	for i := range m {
		p.autoRow(row, i, work, false)
		if err := emit(i, row); err != nil {
			return err
		}
	}
	return nil
}
