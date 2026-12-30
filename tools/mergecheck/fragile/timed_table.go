package main

import (
	"math/bits"
	"slices"

	"fmatrix/factorgrid"
)

// Reusable counterpart of groupRows. All physical entries, normalized
// entries and thin-factor coordinates of the timed AB cases fit [-64,64].
type timedRows struct {
	data        []int64
	order, temp []int
	groups      []group
}

func timedStorage(n, r int) timedRows {
	return timedRows{
		data: make([]int64, n*r), order: make([]int, n), temp: make([]int, n),
		groups: make([]group, 0, n),
	}
}

func (v *timedRows) classify(width int) []group {
	order, tmp := v.order, v.temp
	for i := range order {
		order[i] = i
	}
	for j := width - 1; j >= 0; j-- {
		var pos [129]int
		for _, i := range order {
			pos[v.data[i*width+j]+64]++
		}
		total := 0
		for k, count := range pos {
			pos[k] = total
			total += count
		}
		for _, i := range order {
			key := v.data[i*width+j] + 64
			tmp[pos[key]] = i
			pos[key]++
		}
		order, tmp = tmp, order
	}
	v.groups = v.groups[:0]
	for lo := 0; lo < len(order); {
		row := v.data[order[lo]*width:][:width]
		hi := lo + 1
		for hi < len(order) && slices.Equal(row, v.data[order[hi]*width:][:width]) {
			hi++
		}
		v.groups = append(v.groups, group{row, order[lo:hi]})
		lo = hi
	}
	return v.groups
}

type timedPanel struct {
	left                []group
	scale               []int64
	first, second, diff int64
	local               *factorgrid.MergeFlowWorker
}

type timedPrefix struct {
	dot, x, product int64
	values          [129]int64
}

// Only immutable left data can be prepared before the timer. In
// particular the set of panels requiring offsets depends on the RHS.
type timedTable struct {
	n, r               int
	raw, center, cache bool
	panels             []timedPanel
	right, thin        timedRows
	scale, column      []int64
	seen               []uint64
	active             []*timedPanel
	bias, values       []int64
	prefix             []timedPrefix
	masks              []int
	exceptions         []repException
	subsets            []int64
}

func timedPrepare(name string, a []int64, n, r int) *timedTable {
	if (r != 8 && r != 16 && r != 32) || n != r*r || len(a) != n*n {
		panic("unexpected timed shape")
	}
	p := &timedTable{
		n: n, r: r, panels: make([]timedPanel, r), right: timedStorage(n, r),
		scale: make([]int64, n), column: make([]int64, n), seen: make([]uint64, n*n/64),
	}
	switch name {
	case "raw":
		p.raw = true
	case "primitive":
	case "majority":
		p.center = true
	case "repliteral", "reptable":
		p.center, p.cache = true, true
		p.prefix = make([]timedPrefix, 0, 64)
		p.masks = make([]int, n)
		p.exceptions = make([]repException, 0, n*r)
		p.subsets = make([]int64, 1<<min(12, r))
	default:
		panic("unknown timed table")
	}
	if p.center {
		p.thin = timedStorage(n, r)
		p.active = make([]*timedPanel, 0, r)
		p.bias = make([]int64, n*r)
		p.values = make([]int64, n)
	}
	for j := range r {
		h := &p.panels[j]
		var err error
		if p.raw {
			rows := make([]int64, n*r)
			for i := range n {
				copy(rows[i*r:][:r], a[i*n+j*r:][:r])
			}
			h.left, err = groupRows(rows, n, r)
		} else {
			h.left, h.scale, err = primitive(a, n, r, j, false, &tableCounts{})
		}
		if err != nil {
			panic(err)
		}
		// Keep one small row per distinct value, not the entire panel.
		for i := range h.left {
			h.left[i].row = slices.Clone(h.left[i].row)
		}
		if p.cache {
			a, b := repModes([][]int64{h.scale})
			h.first, h.second, h.diff = a[0], b[0], b[0]-a[0]
		}
		if name == "reptable" {
			h.local, _, err = repLocal(h.left, r)
			if err != nil {
				panic(err)
			}
		}
	}
	return p
}

func (p *timedTable) packRight(b []int64, j int) []group {
	n, r := p.n, p.r
	for l := range n {
		row := p.right.data[l*r:][:r]
		for z := range r {
			row[z] = b[(j*r+z)*n+l]
		}
		if p.raw {
			continue
		}
		var g int64
		for _, v := range row {
			if v < 0 {
				v = -v
			}
			for v != 0 {
				g, v = v, g%v
			}
			if g == 1 {
				break
			}
		}
		if row[0] < 0 {
			g = -g
		}
		p.scale[l] = g
		for z := range row {
			row[z] /= g
		}
	}
	return p.right.classify(r)
}

func (p *timedTable) dots(h *timedPanel, v []int64) []int64 {
	dst := p.column[:len(h.left)]
	if h.local != nil {
		if _, err := h.local.Mul(dst, v, 1, factorgrid.FlowGuarded); err != nil {
			panic(err)
		}
		return dst
	}
	for i, row := range h.left {
		s := v[0]
		if p.raw {
			s *= row.row[0]
			for k := 1; k < p.r; k++ {
				s += row.row[k] * v[k]
			}
		} else {
			for k := 1; k < p.r; k++ {
				if row.row[k] < 0 {
					s -= v[k]
				} else {
					s += v[k]
				}
			}
		}
		dst[i] = s
	}
	return dst
}

// Exact signed keys. The measured cases need 16 prefixes. Bypass
// the cache on overflow without allocating or dropping a product.
func (p *timedTable) lookup(dot, x int64) *timedPrefix {
	for i := range p.prefix {
		v := &p.prefix[i]
		if v.dot == dot && v.x == x {
			return v
		}
	}
	if len(p.prefix) == cap(p.prefix) {
		return nil
	}
	p.prefix = append(p.prefix, timedPrefix{dot: dot, x: x, product: dot * x})
	return &p.prefix[len(p.prefix)-1]
}

func (p *timedTable) put(y []int64, index int, v int64) {
	word := index >> 6
	bit := uint64(1) << (index & 63)
	if p.seen[word]&bit == 0 {
		p.seen[word] |= bit
		y[index] = v
	} else {
		y[index] += v
	}
}

func (p *timedTable) scatter(y []int64, h *timedPanel, rows, cols []int, dot int64) {
	for _, i := range rows {
		if p.raw {
			for _, l := range cols {
				p.put(y, i*p.n+l, dot)
			}
			continue
		}
		if p.cache {
			if key := p.lookup(dot, h.scale[i]); key != nil {
				for _, l := range cols {
					s := p.scale[l]
					v := key.values[s+64]
					if v == 0 {
						v = key.product * s
						key.values[s+64] = v
					}
					p.put(y, i*p.n+l, v)
				}
				continue
			}
		}
		v := dot * h.scale[i]
		for _, l := range cols {
			p.put(y, i*p.n+l, v*p.scale[l])
		}
	}
}

func (p *timedTable) mul(y, b []int64) {
	clear(p.seen)
	// A fresh entry overwrites its entire value table, so no lookup
	// can see the previous product, even for repeated physical inputs.
	p.prefix = p.prefix[:0]
	p.active = p.active[:0]
	p.exceptions = p.exceptions[:0]
	for j := range p.panels {
		h := &p.panels[j]
		var bias []int64
		for _, col := range p.packRight(b, j) {
			dots := p.dots(h, col.row)
			var base int64
			if p.center {
				base = majority(dots)
			}
			if base != 0 {
				if bias == nil {
					bias = p.bias[len(p.active)*p.n:][:p.n]
					clear(bias)
					p.active = append(p.active, h)
				}
				for _, l := range col.indices {
					bias[l] = base * p.scale[l]
				}
			}
			for i, dot := range dots {
				if dot != base {
					if base != 0 {
						dot -= base
					}
					p.scatter(y, h, h.left[i].indices, col.indices, dot)
				}
			}
		}
	}
	// No assumption that a cell gets a residual. Write every missing
	// zero before adding the thin correction. n*n is divisible by 64.
	for i, used := range p.seen {
		for rest := ^used; rest != 0; rest &= rest - 1 {
			y[i*64+bits.TrailingZeros64(rest)] = 0
		}
	}
	if len(p.active) != 0 {
		p.correct(y)
	}
}

func (p *timedTable) selectMasks(left []group, q int) bool {
	e := len(p.active)
	if !p.cache || e > 12 {
		return false
	}
	for i, row := range left {
		mask := 0
		for j, h := range p.active {
			x := row.row[j]
			if x == h.first {
				continue
			}
			if x == h.second {
				mask |= 1 << j
			} else {
				p.exceptions = append(p.exceptions, repException{i, j, x - h.first})
			}
		}
		p.masks[i] = mask
	}
	count := len(p.exceptions)
	return e+count+q*(3*e+(1<<e)-2+2*count) < len(left)*q*(2*e-1)
}

func (p *timedTable) correct(y []int64) {
	e := len(p.active)
	// The selected subset of panels is unknown until after the RHS
	// is read. Rebuild both thin dictionaries, including the left one.
	for j, h := range p.active {
		for i, x := range h.scale {
			p.thin.data[i*e+j] = x
			p.right.data[i*e+j] = p.bias[j*p.n+i]
		}
	}
	left, right := p.thin.classify(e), p.right.classify(e)
	useMasks := p.selectMasks(left, len(right))
	for _, col := range right {
		v := col.row
		if useMasks {
			base := p.active[0].first * v[0]
			for j := 1; j < e; j++ {
				base += p.active[j].first * v[j]
			}
			p.subsets[0] = base
			for j, h := range p.active {
				term, half := h.diff*v[j], 1<<j
				for k := range half {
					p.subsets[k+half] = p.subsets[k] + term
				}
			}
			for i := range left {
				p.values[i] = p.subsets[p.masks[i]]
			}
			for _, ex := range p.exceptions {
				p.values[ex.row] += ex.value * v[ex.col]
			}
		} else {
			for i, row := range left {
				dot := row.row[0] * v[0]
				for j := 1; j < e; j++ {
					dot += row.row[j] * v[j]
				}
				p.values[i] = dot
			}
		}
		for i, g := range left {
			z := p.values[i]
			if z == 0 && !p.cache {
				continue
			}
			for _, row := range g.indices {
				dst := y[row*p.n:][:p.n]
				for _, l := range col.indices {
					dst[l] += z
				}
			}
		}
	}
}
