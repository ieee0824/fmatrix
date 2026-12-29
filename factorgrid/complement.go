package factorgrid

// Choose the last point and pair each set containing it with its
// complement. Colex complements reverse rank, even for copied endpoints.
func complementPlan(l *layer, method JohnsonMethod) *Johnson {
	p := &Johnson{method: method, rows: l.rows, cols: l.cols, k: l.k, r: l.r, n: l.at(l.k, l.r), q: l.base}
	h, q := l.k-1, l.r-1
	if q == 0 {
		p.f = inclusion{offset: []int{0}, size: 1}
	} else {
		b, ok := combinations(h, q, p.n/2)
		if !ok {
			panic("invalid complement layer")
		}
		p.f = b.inclusion()
	}
	if method == SplitPairs || method == RedirectPairs || method == PrunedPairs && l.base != 2 {
		p.relabelPairs(p.rows, q&1 != 0, false)
		p.relabelPairs(p.cols, false, q&1 != 0)
		return p
	}
	if method == PrunedPairs {
		p.relabelPairs(p.rows, q&1 != 0, true)
		p.relabelPairs(p.cols, false, q&1 == 0)
		return p
	}
	// Absorb (-1)^(q-1) into the first output and second input.
	// The internal mixing blocks are then symmetric for every rank.
	p.relabelPairs(p.rows, q&1 == 0, false)
	p.relabelPairs(p.cols, false, q&1 == 0)
	return p
}

func (p *Johnson) relabelPairs(a []place, flipFirst, flipSecond bool) {
	n := p.n / 2
	for i, v := range a {
		rank := v.index()
		w := rank - n
		if rank < n {
			w = p.f.size + n - 1 - rank
		}
		if v.word < 0 {
			w = ^w
		}
		a[i].word = w
		if rank >= n && flipFirst || rank < n && flipSecond {
			a[i].scale = -v.scale
		}
	}
}

func (p *Johnson) pairStats(input int) Stats {
	n := p.n / 2
	lo := p.f.size - n
	s := Stats{CoreRows: p.n, CoreCols: p.n, IndexBytes: p.indexBytes(),
		Additions: input - p.n + 2*(2*p.r+1)*lo, Multiplies: len(p.rows) + len(p.cols)}
	if p.method == SplitPairs || p.method == RedirectPairs {
		c := lo
		extra := 0
		if p.r >= 3 {
			c = p.f.offset[p.r-3] - n
		}
		if p.r >= 4 {
			extra = p.f.size - p.f.offset[p.r-4]
		}
		s.Additions += 3*n + 2 - c
		s.Multiplies += lo + extra
		return s
	}
	end := p.f.size
	for j, start := range p.f.offset {
		count := end - start
		switch p.r - 1 - j {
		case 0:
			s.Additions += 3 * count
		case 1:
			s.Additions += count
			s.Multiplies += count
		case 2:
			s.Additions += 3 * count
			s.Multiplies += 2 * count
		default:
			s.Additions += 2 * count
			s.Multiplies += 4 * count
		}
		end = start
	}
	if p.method == PrunedPairs {
		c := p.f.offset[p.r-3] - n
		s.Additions -= 2*c + n - 2
		s.Multiplies += n
	}
	return s
}

// Mix corresponding subset sums. With t=q-j, the off-diagonal
// is 2 and the diagonal is (-1)^(t-1)*2^t. No division by two.
func mixPairs(a, b []int64, t int) {
	switch t {
	case 0:
		for i, u := range a {
			v := b[i]
			s := u - v
			a[i], b[i] = v-s, u+s
		}
	case 1:
		for i, u := range a {
			s := 2 * (u + b[i])
			a[i], b[i] = s, s
		}
	case 2:
		for i, u := range a {
			v := b[i]
			s := u - v
			a[i], b[i] = -2*(s+u), 2*(s-v)
		}
	default:
		d := int64(1) << t
		if t&1 == 0 {
			d = -d
		}
		for i, u := range a {
			v := b[i]
			a[i], b[i] = d*u+2*v, 2*u+d*v
		}
	}
}

func (p *Johnson) pairs(x []int64) {
	a, b := x[:p.f.size], x[p.f.size:]
	p.f.down(a)
	p.f.down(b)
	end := p.f.size
	for j, start := range p.f.offset {
		mixPairs(a[start:end], b[start:end], p.r-1-j)
		end = start
	}
	p.f.up(a)
	p.f.up(b)
}

func (m JohnsonMethod) folded() bool {
	return m == ComplementPairs || m == PrunedPairs || m == SplitPairs || m == RedirectPairs
}
