package orbit

// q is a charged signed value width (zero disables the stream).
// Each nonempty row is paid for by the global anchor choice. Each
// nonempty column is local to one incoming arc.
type spaceField struct {
	q, id int
	rows  bool
}

func (f spaceField) column() bool { return f.q != 0 && !f.rows }

func (f spaceField) item(v int64) int64 {
	if v == 0 {
		return 0
	}
	if f.q == 0 || valueWidth(v) > f.q {
		return spaceInfinity
	}
	if v == 1 || v == -1 {
		return int64(f.id)
	}
	return int64(f.id + f.q)
}

// Intersect short closed arcs in the wrapping word. Measure endpoints
// relative to the first arc. Only take z+length after the overlap test:
// both lengths are <= 2^32-1, but the initial displacement can wrap.
type spaceRange struct {
	start, lo, hi int64
	set           bool
}

func (r *spaceRange) add(start, length int64) bool {
	if !r.set {
		r.set, r.start, r.hi = true, start, length
		return true
	}
	z := start - r.start
	if z < -length || z > r.hi {
		return false
	}
	r.lo, r.hi = max(r.lo, z), min(r.hi, z+length)
	return r.lo <= r.hi
}

// Both streams enabled, neither offset nor residual forced. Away
// from 0, +/-1 and those three points translated by each observation,
// every feasible offset pays the same full nonunit charge.
func spaceOffset(d []int64, x, y spaceField, freq map[int64]int) (price, offset int64) {
	var r spaceRange
	if y.q < 8 {
		h := int64(1) << (8*y.q - 1)
		r.add(-h, 2*h-1)
	}
	clear(freq)
	for _, v := range d {
		if x.q < 8 {
			h := int64(1) << (8*x.q - 1)
			if !r.add(v-h+1, 2*h-1) {
				return spaceInfinity, 0
			}
		}
		freq[v]++
	}
	price = spaceInfinity
	try := func(b int64) {
		if z := b - r.start; r.set && (z < r.lo || z > r.hi) {
			return
		}
		c := y.item(b) + int64(x.id+x.q)*int64(len(d)-freq[b]) -
			int64(x.q)*int64(freq[b-1]+freq[b+1])
		if c < price {
			price, offset = c, b
		}
	}
	try(0)
	try(1)
	try(-1)
	try(r.start + r.lo)
	for _, v := range d {
		try(v)
		try(v - 1)
		try(v + 1)
	}
	return price, offset
}

func (s *spaceSolver) groupPrice(u, v, h, anchor int, sign int64, x, y spaceField) (int64, int64) {
	rows := s.rows[s.ends[h]:s.ends[h+1]]
	var b int64
	switch {
	case anchor >= 0:
		b = s.at(anchor, v) - sign*s.at(anchor, u)
	case y.q == 0:
		// A disabled offset stream forces zero.
	case x.q == 0:
		b = s.at(rows[0], v) - sign*s.at(rows[0], u)
	default:
		for j, i := range rows {
			s.diff[j] = s.at(i, v) - sign*s.at(i, u)
		}
		return spaceOffset(s.diff[:len(rows)], x, y, s.hist[h])
	}
	c := y.item(b)
	for _, i := range rows {
		if c >= spaceInfinity {
			break
		}
		c += x.item(s.at(i, v) - sign*s.at(i, u) - b)
	}
	return min(c, spaceInfinity), b
}

// Optional dst receives the offsets associated with the minimum,
// allowing emission to repeat the exact same choices as construction.
func (s *spaceSolver) edgePrice(f spaceForm, u, v int, dst []int64) (int64, int64) {
	best, selected := spaceInfinity, int64(1)
	for _, sign := range [...]int64{1, -1} {
		if sign < 0 && (u == 0 || s.opt.NoSigns) {
			break
		}
		// A mask bit forbids the corresponding column header.
		for mask := 0; mask < 4; mask++ {
			x, y := f.data, f.bias
			if mask&1 != 0 {
				if !x.column() {
					continue
				}
				x = spaceField{}
			}
			if mask&2 != 0 {
				if !y.column() {
					continue
				}
				y = spaceField{}
			}
			var cost int64
			if u != 0 {
				cost += 8
			}
			if x.column() {
				cost += 16
			}
			if y.column() {
				cost += 16
			}
			for h, anchor := range f.anchor {
				c, b := s.groupPrice(u, v, h, anchor, sign, x, y)
				cost += c
				if cost >= best {
					break
				}
				s.guess[h] = b
			}
			if cost < best {
				best, selected = cost, sign
				copy(dst, s.guess)
			}
		}
	}
	return best, selected
}

// compiler.emit refits by the arithmetic objective. Write only the
// selected storage coefficients into a temporary Plan, then use Pack
// unchanged for the actual widths, orientations and execution format.
func (s *spaceSolver) pack() *Packed {
	tree := make([]edge, s.n)
	for i := range tree {
		tree[i] = edge{u: s.parents[i+1], v: i + 1}
	}
	order := rootTree(tree, s.n)
	p := &Plan{m: s.m, n: s.n, g: s.g, links: make([]link, s.n)}
	offsets := make([]int64, len(s.guess))
	add := func(i int, coeff int64) {
		if coeff != 0 {
			p.row = append(p.row, int32(i))
			p.coef = append(p.coef, coeff)
		}
	}
	for j := range order {
		e := order[s.n-1-j]
		cost, sign := s.edgePrice(s.winner, e.u, e.v, offsets)
		if cost == spaceInfinity {
			panic("orbit: lost feasible space edge")
		}
		if e.u == 0 {
			p.stat.RootEdges++
		}
		start := len(p.row)
		for h, b := range offsets {
			add(h, b)
		}
		mid := len(p.row)
		for i := range s.m {
			add(i, s.at(i*s.n, e.v)-sign*s.at(i*s.n, e.u)-offsets[s.group(i)])
		}
		p.stat.Offsets += mid - start
		p.stat.Residuals += len(p.row) - mid
		p.links[j] = link{int32(e.v - 1), int32(sign) * int32(e.u), int32(mid), int32(len(p.row))}
	}
	if p.stat.Offsets > 0 && s.g > 1 {
		p.labels = make([]int32, s.m)
		for i, h := range s.labels {
			p.labels[i] = int32(h)
		}
	}
	return p.Pack()
}
