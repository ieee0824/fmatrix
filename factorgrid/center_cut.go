package factorgrid

import "math/bits"

// CutPrice returns the exact single-vector arithmetic price minimized
// by CenterCut, CenterBundle, CenterNewton, CenterGuided or CenterRegroup.
// Charge each scalar multiplication, even by 0 and 1,
// and each addition. Stats counts only operations in the final stream.
// Returns 0 for constructions without this objective.
func (p *Centered) CutPrice() uint64 { return p.cutPrice }

// Cost at a node with n input columns is n + extra. After projection
// to p row groups and q column groups the direct choice has extra
// (n-q) + p*(2*q-1) - n. This form is symmetric between the two sides.
func centerExcess(p, q int) int64 { return 2*int64(p)*int64(q) - int64(p) - int64(q) }

type centerCutPlan struct {
	active   uint64
	step     *[64]int
	extra    int64
	children []*centerCutPlan // take the first len(children) points in turn
}

func centerKinds(z []centerLabel, ids []int) int {
	var seen [129]bool
	n := 0
	for _, i := range ids {
		k := z[i].offset + 64
		if !seen[k] {
			seen[k] = true
			n++
		}
	}
	return n
}
func centerTypes(z []centerLabel) int {
	var seen [129]bool
	n := 0
	for _, x := range z {
		k := x.offset + 64
		if !seen[k] {
			seen[k] = true
			n++
		}
	}
	return n
}

// Solve all stopping positions along a chain of skips. Every split
// adds the two incidences plus the child's extra. Until a child is
// solved, distinct offsets give a lower bound above degree zero. A suffix minimum
// lets one test rule out the entire remaining chain. Return nil if
// no plan has extra strictly below cap, or the visit budget ran out.
func (c *centerCompiler) planCut(x, y []centerLabel, cap int64, degree int, stepSize *[64]int) *centerCutPlan {
	if !c.spend(uint64(len(x))+uint64(len(y))) || cap <= 0 {
		return nil
	}
	if degree == 0 {
		return &centerCutPlan{}
	}
	active := centerSupport(x) & centerSupport(y)
	if stepSize != nil {
		active, stepSize = centerRegroup(x, y, active, stepSize)
	}
	r, _ := centerGroups(x, active)
	s, _ := centerGroups(y, active)
	p, q := len(r), len(s)
	best := min(cap, centerExcess(p, q))
	var answer *centerCutPlan
	if best < cap {
		answer = &centerCutPlan{extra: best, active: active, step: stepSize}
	}
	a, b := centerTypes(r), centerTypes(s)
	if active == 0 || int64(p+q-2)+2*int64((a-1)*(b-1)) >= best {
		return answer
	}
	rx, sy := c.route(r), c.route(s)
	if c.full {
		return nil
	}
	type step struct {
		bit                  int
		floor, total, suffix int64
	}
	var path [64]step
	length := 0
	var sum int64
	for m := active; m != 0; m &= m - 1 {
		bit := bits.TrailingZeros64(m)
		ix, iy := rx.at(bit), sy.at(bit)
		var floor int64
		if degree > 1 {
			floor = centerExcess(centerKinds(r, ix), centerKinds(s, iy))
		}
		sum += int64(len(ix)+len(iy)) + floor
		if sum >= best {
			break
		}
		price := sum + centerExcess(rx.live[bit+1], sy.live[bit+1])
		path[length] = step{bit, floor, price, price}
		length++
	}
	for i := length - 2; i >= 0; i-- {
		path[i].suffix = min(path[i].total, path[i+1].suffix)
	}
	var delta int64
	var selected []*centerCutPlan
	for _, step := range path[:length] {
		if step.suffix+delta >= best {
			break
		}
		bit := step.bit
		ix, iy := rx.at(bit), sy.at(bit)
		xx := centerSelected(r, ix, bit)
		yy := centerSelected(s, iy, bit)
		child := c.planCut(xx, yy, best-(step.suffix+delta-step.floor), degree-1, stepSize)
		if c.full {
			return nil
		}
		if child == nil {
			break
		}
		delta += child.extra - step.floor
		selected = append(selected, child)
		if cost := step.total + delta; cost < best {
			best = cost
			answer = &centerCutPlan{extra: cost, children: selected, active: active, step: stepSize}
		}
	}
	return answer
}

// cutKernel supplies the coefficients for an already chosen plan.
// Selection takes a signed finite difference. Skipping preserves it.
type cutKernel interface {
	take(int) cutKernel
	close([]centerLabel, []centerLabel)
}

type centerUnit struct {
	c      *centerCompiler
	h, neg int
}

func (u centerUnit) take(bit int) cutKernel {
	u.h++
	u.neg += int((u.c.p ^ u.c.q) >> bit & 1)
	return u
}
func (u centerUnit) close(x, y []centerLabel) { u.c.closeAll(x, y, u.h, u.neg) }

// Rebuild only the selected routes. A column merge must occur after
// its take branch. Restore rows in the opposite order, using a copy
// followed by the selected branch's contribution where needed.
func (c *centerCompiler) writeCut(plan *centerCutPlan, x, y []centerLabel, k cutKernel) {
	if c.full {
		return
	}
	active := centerSupport(x) & centerSupport(y)
	if plan.step != nil {
		active = plan.active
		kernel := k.(centerStride)
		kernel.step = plan.step
		k = kernel
	}
	r, id := centerGroups(x, active)
	s, jd := centerGroups(y, active)
	c.centerSum(s, y, jd)
	if len(plan.children) == 0 {
		k.close(r, s)
		c.centerScatter(x, r, id)
		return
	}
	rx, sy := c.route(r), c.route(s)
	if c.full {
		return
	}
	take := make([]wire, len(rx.members))
	used := uint64(0)
	last := 0
	for _, child := range plan.children {
		bit := bits.TrailingZeros64(active)
		used |= uint64(1) << bit
		active &= active - 1
		last = bit
		ix, iy := rx.at(bit), sy.at(bit)
		xx, yy := centerSelected(r, ix, bit), centerSelected(s, iy, bit)
		c.writeCut(child, xx, yy, k.take(bit))
		if c.full {
			return
		}
		for j := range ix {
			take[rx.start[bit]+j] = xx[j].value
		}
		for _, i := range iy {
			if int(sy.merge[i]) == bit {
				j := sy.target[i]
				s[j].value = c.add(s[j].value, s[i].value)
			}
		}
	}
	// Only unprocessed coordinates can correct the terminal score.
	cols := s[:0]
	for i, v := range s {
		if int(sy.merge[i]) > last {
			v.mask &= active
			cols = append(cols, v)
		}
	}
	for i := range r {
		if int(rx.merge[i]) > last {
			k.close(r[i:i+1], cols)
		}
		if c.full {
			return
		}
	}
	for used != 0 {
		bit := bits.Len64(used) - 1
		used &^= uint64(1) << bit
		// Copy just the remaining suffix. Earlier take contributions
		// belong to their individual rows, even across later merges.
		for j, i := range rx.at(bit) {
			if int(rx.merge[i]) == bit {
				r[i].value = r[rx.target[i]].value
			}
			r[i].value = c.add(r[i].value, take[rx.start[bit]+j])
		}
	}
	c.centerScatter(x, r, id)
}

func (c *centerCompiler) cutProduct(k cutKernel) (*Centered, error) {
	return c.cutDegree(k, 65)
}
func (c *centerCompiler) cutDegree(k cutKernel, degree int) (*Centered, error) {
	return c.cutWeighted(k, degree, nil)
}
func (c *centerCompiler) cutWeighted(k cutKernel, degree int, weights *[64]int) (*Centered, error) {
	node := c.planCut(c.rows, c.cols, 1<<62, degree, weights)
	if c.full || node == nil {
		return nil, ErrCenterLimit
	}
	c.writeCut(node, c.rows, c.cols, k)
	p, err := c.program()
	if err != nil {
		return nil, err
	}
	p.cutPrice = uint64(node.extra) + uint64(c.inputs)
	return p, nil
}
