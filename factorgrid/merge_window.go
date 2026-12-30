package factorgrid

// MergeWindowStats refers to the direction of construction. Peak and
// Initial are saved-value counts at output boundaries, excluding the
// accumulator. Area is the sum of those counts. Travel is the sum of
// absolute displacements. Checks bounds the charged planning work.
type MergeWindowStats struct {
	Radius, States, Initial, Peak, Moved, OrderBytes int
	InitialArea, Area, Travel, Checks                uint64
}

// FirstUseWindow chooses an output order with absolute displacement
// at most radius. It minimizes peak liveness, then area, then travel,
// for the given tree and first-use rule. The result always writes the
// original output positions. No order bytes are used for the identity.
//
// Checks limits the work specified in MERGE_WINDOW.md (zero means
// 2^26). The effective radius is clipped at output count minus one.
// An oversized mask or price table also returns ErrMergeLimit.
func (p *MergeTree) FirstUseWindow(radius int, checks uint64) (*MergeFirst, MergeWindowStats, error) {
	var z MergeWindowStats
	if p == nil || p.Rows() == 0 || p.Cols() == 0 || radius < 0 {
		return nil, z, ErrShape
	}
	m := len(p.program.out)
	d := min(radius, m-1)
	if d > 15 {
		return nil, z, ErrMergeLimit
	}
	count := windowCount(d)
	if uint64(count)*uint64(m+1) > uint64(linearMax) || 1<<(2*d) > linearMax {
		return nil, z, ErrMergeLimit
	}
	if checks == 0 {
		checks = 1 << 26
	}
	bill := uint64(m + len(p.program.in) + len(p.program.code))
	if d > 0 {
		uses := uint64(m) + 2*uint64(p.program.adds)
		bill += uint64(count) * (uint64(m+1)*uint64(2*d+3) + uint64(2*d)*(uint64(len(p.program.code))+uses))
	}
	if bill > checks {
		return nil, z, ErrMergeLimit
	}
	a := unpackTape(&p.program)
	e := a.windowEvents()
	z.Radius, z.States, z.Checks = d, count, bill
	for _, b := range e.buckets {
		z.Initial = max(z.Initial, b.base)
		z.InitialArea += uint64(b.base)
	}
	z.Peak, z.Area = z.Initial, z.InitialArea
	if d == 0 || z.Initial == 0 {
		return p.makeFirst(&a), z, nil
	}
	s := makeWindowStates(d, count)
	prices := s.priceTable(m, &e)
	peak := s.minimum(m, prices)
	order, dist := s.plan(m, prices, peak)
	z.Peak, z.Area, z.Travel = int(peak), dist.area, dist.travel

	roots := make([]int, m)
	for i, x := range order {
		roots[i] = a.roots[x]
		if i != x {
			z.Moved++
		}
	}
	a.roots = roots
	q := p.makeFirst(&a)
	if z.Moved > 0 {
		q.setOrder(d, order)
	}
	z.OrderBytes = len(q.move)
	if q.DirectWorkLen() != z.Peak {
		panic("window price does not match execution")
	}
	return q, z, nil
}

func (p *MergeFirst) setOrder(d int, order []int) {
	p.radius = d
	if d <= 7 {
		p.move = make([]byte, (len(order)+1)/2)
		for i, j := range order {
			p.move[i>>1] |= byte(j-i+d) << ((uint(i) & 1) * 4)
		}
	} else {
		p.move = make([]byte, len(order))
		for i, j := range order {
			p.move[i] = byte(j - i + d)
		}
	}
}

// ExecutionOrder returns a copy of the physical output indices in
// evaluation order. For a ByRows tree these are columns of the matrix.
func (p *MergeFirst) ExecutionOrder() []int {
	idx := make([]int, p.outputs)
	for i := range idx {
		idx[i] = p.physical(i)
	}
	return idx
}
