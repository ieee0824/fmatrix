package factorgrid

// Physical rows use the same zero-based positions as the definitions
// preceding them. Each list has distinct positive source IDs.
type carryInput struct {
	base, named int
	offset      []int
	refs        []uint32
}

func (a carryInput) list(i int) []uint32 { return a.refs[a.offset[i]:a.offset[i+1]] }

func carryInputOf[T tapeIndex](p *MergeTape, l tapeLists[T]) carryInput {
	named := p.layout.Named
	a := carryInput{base: 1 + p.inputs + len(p.products), named: named,
		offset: make([]int, named+p.outputs+1), refs: make([]uint32, 0, len(l.refs))}
	j, group := 0, 0
	for i := 0; i+1 < len(a.offset); i++ {
		k := 2
		if len(l.lengths) > 0 {
			k = int(l.lengths[i])
		} else if i >= named {
			for i-named >= int(p.runs[group].end) {
				group++
			}
			k = int(p.runs[group].arity)
		}
		// An empty output in a one-term Run reads the immutable zero.
		for _, x := range l.refs[j : j+k] {
			if x != 0 {
				a.refs = append(a.refs, uint32(x))
			}
		}
		j += k
		a.offset[i+1] = len(a.refs)
	}
	return a
}

type carryOccurrence struct {
	end, start int32
}
type carryLink struct {
	x     uint32
	start int32
}
type carrySuffix struct {
	left [carryForms]int
	pin  [carryForms]uint32
	best [2]carryLink
	xor  uint32
}

func (v *carrySuffix) push(x uint32, start int32) {
	link := carryLink{x, start}
	if v.best[0].x == 0 || start < v.best[0].start {
		v.best[1], v.best[0] = v.best[0], link
	} else if v.best[1].x == 0 || start < v.best[1].start {
		v.best[1] = link
	}
}

// Each form is hereditary on intervals of length at least two. Scan
// in source time, without forming any pairwise row intersections.
func (a carryInput) extend(i int, old *carrySuffix, last []carryOccurrence, uses []int32) carrySuffix {
	var z carrySuffix
	for j := range z.left {
		z.left[j] = -1
	}
	b := a.list(i)
	same := i > 0 && i != a.named && len(b) == len(a.list(i-1))
	z.left[carryPlain] = i
	if same {
		z.left[carryPlain] = old.left[carryPlain]
		// last[x].end is one plus the row where x last occurred.
		for _, x := range b {
			v := last[x]
			if int(v.end) != i {
				continue
			}
			if z.left[carryFan] < 0 || int(v.start) < z.left[carryFan] {
				z.left[carryFan] = int(v.start)
				z.pin[carryFan] = x
			}
			if len(b) >= 2 {
				from := old.best[0]
				if from.x == x {
					from = old.best[1]
				}
				s := int32(i - 1)
				if from.x != 0 {
					s = from.start
				}
				z.push(x, s)
			}
		}
		if z.best[0].x != 0 {
			z.left[carryWalk] = int(z.best[0].start)
		}
		if len(b) > 0 {
			a.progressions(i, b, old, &z, last, uses)
		}
	}
	for _, x := range b {
		v := &last[x]
		if !same || int(v.end) != i {
			v.start = int32(i)
		}
		v.end = int32(i + 1)
		z.xor ^= x
	}
	return z
}

// With at most one mismatch, XOR of the unmatched IDs is the exact
// sole missing ID, not a probabilistic equality test. Count matches
// individually with last[] first. No wraparound between endpoint IDs.
func (a carryInput) progressions(i int, b []uint32, old, z *carrySuffix, last []carryOccurrence, uses []int32) {
	extend := func(m carryForm, ok bool) {
		z.left[m] = i - 1
		if ok && old.left[m] >= 0 {
			z.left[m] = old.left[m]
		}
	}
	var prev uint32
	var chain carryForm
	if i < a.named {
		prev = uint32(a.base + i - 1)
		for _, x := range b {
			if x == prev {
				chain = carryChain
				if uses[i-1] == 1 {
					chain = carryOnly
				}
				extend(chain, true)
				break
			}
		}
	}
	for _, form := range [2]carryForm{carryPlainUp, carryPlainDown} {
		step := form.step()
		left := old.xor
		var miss uint32
		num := 0
		for _, x := range b {
			y := int(x) - step
			if y > 0 && y < len(last) && int(last[y].end) == i {
				left ^= uint32(y)
			} else {
				num++
				miss = x
				if num > 1 {
					break
				}
			}
		}
		switch num {
		case 0:
			m := form
			if z.left[carryWalk] >= 0 {
				m += carryWalk
			}
			extend(m, true)
		case 1:
			if len(b) > 1 && miss == left {
				m := form + carryFan
				z.pin[m] = miss
				extend(m, old.pin[m] == miss)
			}
		}
		// Drop the producer from the receiving list. Every other
		// position must be shifted. The unused old position is free
		// at the first link but fixed to the prior producer later.
		if chain != 0 && (num == 0 || num == 1 && miss == prev) {
			if num == 0 {
				left = uint32(int(prev) - step)
			}
			extend(form+chain, int(left) == a.base+i-2)
		}
	}
}

// Prices include one bit per reverse scatter. The last word is rounded
// only when comparing complete tables, never once per run.
type carryCost struct {
	bits         int64
	reads, saved int
}

func (a carryCost) plus(r carryRun, width int) carryCost {
	n := r.reads()
	return carryCost{a.bits + 64 + int64(width)*int64(r.indices()) + int64(n), a.reads + n, a.saved + r.skipped()}
}
func (a carryCost) better(b carryCost) bool {
	if a.bits != b.bits {
		return a.bits < b.bits
	}
	if a.reads != b.reads {
		return a.reads < b.reads
	}
	return a.saved > b.saved
}

type carryTrace struct {
	run  carryRun
	pin  uint32
	walk [2]uint32
}

// For each form the price is affine in run length at fixed arity.
// The order of competing starts cannot change during extension. Drop
// dominated starts from the back and expired ones from the front.
func (a carryInput) optimize(width int) ([]carryTrace, carryCost) {
	n := len(a.offset) - 1
	last := make([]carryOccurrence, a.base+a.named)
	uses := make([]int32, a.named)
	for _, x := range a.refs {
		if int(x) >= a.base {
			uses[int(x)-a.base]++
		}
	}
	dp := make([]carryCost, n+1)
	trace := make([]carryTrace, n)
	var queues [carryForms][]int
	var prev carrySuffix
	for i := range n {
		curr := a.extend(i, &prev, last, uses)
		trace[i].walk = [2]uint32{curr.best[0].x, curr.best[1].x}
		k := len(a.list(i))
		for m := carryPlain; m < carryForms; m++ {
			minStart := curr.left[m]
			q := queues[m]
			if minStart < 0 {
				queues[m] = q[:0]
				continue
			}
			for len(q) > 0 && q[0] < minStart {
				q = q[1:]
			}
			start := i
			if m != carryPlain {
				start--
			}
			price := func(j int) carryCost {
				return dp[j].plus(makeCarryRun(m, i+1-j, k), width)
			}
			u := price(start)
			for len(q) > 0 && !price(q[len(q)-1]).better(u) {
				q = q[:len(q)-1]
			}
			q = append(q, start)
			queues[m] = q
			best := price(q[0])
			if m == carryPlain || best.better(dp[i+1]) {
				dp[i+1] = best
				trace[i].run = makeCarryRun(m, i+1-q[0], k)
				trace[i].pin = curr.pin[m]
			}
		}
		prev = curr
	}
	return trace, dp[n]
}
