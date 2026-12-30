package orbit

import "unsafe"

// Packed represents the same linear map as Plan. Terms of coefficient
// +1 and -1 need only an index. Other coefficients are retained at the
// narrowest common signed width in each of the two streams. The choice
// of row or column order minimizes the array payload, not elapsed time.
type Packed struct {
	m, n, g    int
	labels     []int32
	send       []transfer
	bias, data stream
	stat       PackedStats
}

type transfer struct{ child, parent int32 }

// PackedStats counts exact scalar operations and the arrays used
// for each set of terms. PayloadBytes excludes Go object headers.
type PackedStats struct {
	Residuals, Offsets, NonUnits, Transfers int
	ResidualRows, OffsetRows                bool
	PayloadBytes                            uint64
}

func (p *Packed) Stats() PackedStats { return p.stat }
func (p *Packed) Rows() int          { return p.m }
func (p *Packed) Cols() int          { return p.n }

// Operations charges one addition/subtraction per term and per
// transfer, and only nonunit multiplications. Initializing an
// accumulator and copying the group sums are assignments.
func (p *Packed) Operations() (products, adds int) {
	return p.stat.NonUnits, p.stat.Transfers + p.stat.Residuals + p.stat.Offsets
}

func (p *Packed) RetainedBytes() uint64 {
	bytes := uint64(unsafe.Sizeof(*p)) + p.stat.PayloadBytes
	if p.bias != nil {
		bytes += p.bias.header()
	}
	if p.data != nil {
		bytes += p.data.header()
	}
	return bytes
}

// Pack drops root transfers, sorts positive and negative unit
// terms into consecutive ranges, and retains no alias of p.
func (p *Plan) Pack() *Packed {
	if p == nil || p.m == 0 {
		return nil
	}
	q := &Packed{m: p.m, n: p.n, g: p.g}
	q.labels = make([]int32, len(p.labels))
	copy(q.labels, p.labels)
	q.send = make([]transfer, 0, p.n-p.stat.RootEdges)
	for _, e := range p.links {
		if e.parent != 0 {
			q.send = append(q.send, transfer{e.column, e.parent})
		}
	}
	q.stat = PackedStats{
		Residuals: p.stat.Residuals, Offsets: p.stat.Offsets, Transfers: len(q.send),
		PayloadBytes: 4*uint64(cap(q.labels)) + 8*uint64(cap(q.send)),
	}
	q.bias = q.encode(p, true, q.g, q.stat.Offsets)
	q.data = q.encode(p, false, q.m, q.stat.Residuals)
	return q
}

type stream interface {
	apply(dst, x []int64, width int)
	header() uint64
}

type span struct{ key, plus, minus, end int32 }
type index interface{ uint8 | uint16 | uint32 }
type scalar interface{ int8 | int16 | int32 | int64 }
type entries[I index, V scalar] struct {
	spans  []span
	ids    []I
	values []V
	rows   bool
}

func (t *entries[I, V]) header() uint64 { return uint64(unsafe.Sizeof(*t)) }

func each(p *Plan, bias bool, f func(r, c int, v int64)) {
	var prev int32
	for _, e := range p.links {
		lo, hi := e.biasEnd, e.end
		if bias {
			lo, hi = prev, e.biasEnd
		}
		for j := lo; j < hi; j++ {
			f(int(p.row[j]), int(e.column), p.coef[j])
		}
		prev = e.end
	}
}

func idWidth(d int) int {
	if d <= 256 {
		return 1
	}
	if d <= 65536 {
		return 2
	}
	return 4
}

func valueWidth(x int64) int {
	switch {
	case int64(int8(x)) == x:
		return 1
	case int64(int16(x)) == x:
		return 2
	case int64(int32(x)) == x:
		return 4
	default:
		return 8
	}
}

type layout struct {
	p                                  *Plan
	bias, rows                         bool
	size, count, active, nonunit, word int
}

// Each nonempty outer index takes one 16-byte span. Each item takes
// one inner index. The nonunit value array costs the same either way.
func (q *Packed) encode(p *Plan, bias bool, m, count int) stream {
	if count == 0 {
		return nil
	}
	n := p.n
	seenR, seenC := make([]bool, m), make([]bool, n)
	nr, nc := 0, 0
	l := layout{p: p, bias: bias, count: count, word: 1}
	each(p, bias, func(r, c int, v int64) {
		if !seenR[r] {
			seenR[r] = true
			nr++
		}
		if !seenC[c] {
			seenC[c] = true
			nc++
		}
		if v != 1 && v != -1 {
			l.nonunit++
			l.word = max(l.word, valueWidth(v))
		}
	})
	rowCost := 16*uint64(nr) + uint64(idWidth(n))*uint64(count)
	colCost := 16*uint64(nc) + uint64(idWidth(m))*uint64(count)
	l.rows = rowCost < colCost
	id := idWidth(m)
	l.size, l.active = n, nc
	if l.rows {
		l.size, l.active, id = m, nr, idWidth(n)
	}
	if bias {
		q.stat.OffsetRows = l.rows
	} else {
		q.stat.ResidualRows = l.rows
	}
	q.stat.NonUnits += l.nonunit
	q.stat.PayloadBytes += min(rowCost, colCost) + uint64(l.word)*uint64(l.nonunit)
	switch id {
	case 1:
		return makeStream[uint8](l)
	case 2:
		return makeStream[uint16](l)
	default:
		return makeStream[uint32](l)
	}
}

func makeStream[I index](l layout) stream {
	switch l.word {
	case 1:
		return fillStream[I, int8](l)
	case 2:
		return fillStream[I, int16](l)
	case 4:
		return fillStream[I, int32](l)
	default:
		return fillStream[I, int64](l)
	}
}

type cursor struct{ plus, minus, other, coef int32 }

func fillStream[I index, V scalar](l layout) stream {
	t := &entries[I, V]{
		spans: make([]span, 0, l.active), rows: l.rows,
		ids: make([]I, l.count), values: make([]V, l.nonunit),
	}
	pos := make([]cursor, l.size)
	each(l.p, l.bias, func(r, c int, v int64) {
		key := c
		if l.rows {
			key = r
		}
		s := &pos[key]
		switch v {
		case 1:
			s.plus++
		case -1:
			s.minus++
		default:
			s.other++
		}
	})
	var prefix, values int32
	for j, c := range pos {
		plus := prefix + c.plus
		minus := plus + c.minus
		end := minus + c.other
		if end == prefix {
			continue
		}
		t.spans = append(t.spans, span{int32(j), plus, minus, end})
		pos[j] = cursor{prefix, plus, minus, values}
		prefix = end
		values += c.other
	}
	each(l.p, l.bias, func(r, c int, v int64) {
		if l.rows {
			r, c = c, r
		}
		s := &pos[c]
		switch v {
		case 1:
			t.ids[s.plus] = I(r)
			s.plus++
		case -1:
			t.ids[s.minus] = I(r)
			s.minus++
		default:
			t.ids[s.other] = I(r)
			s.other++
			t.values[s.coef] = V(v)
			s.coef++
		}
	})
	return t
}
