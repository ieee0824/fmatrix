//go:build armprobe || chainbench

package blockdot

import (
	"math"

	"fmatrix/internal/roworder"
)

// OrderedRefs4 restores the original outputs in any order without reading
// them. Each aligned 32-bit header holds the output row and a count opcode.
// IDs and exceptional counts occupy a separate sequential 16-bit stream.
type OrderedRefs4 struct {
	left          Factors4
	desc          []uint32
	data          []uint16
	reads, starts int
}

func (p *OrderedRefs4) Bytes() int          { return p.left.parts.Bytes() + p.ReferenceBytes() }
func (p *OrderedRefs4) ReferenceBytes() int { return 4*len(p.desc) + 2*len(p.data) }
func (p *OrderedRefs4) WorkLen4() int       { return p.left.WorkLen4() }
func (p *OrderedRefs4) Reads() int          { return p.reads }
func (p *OrderedRefs4) Starts() int         { return p.starts }

// OrderRows borrows the encoded class indices for offline planning. The
// returned row contents must not be changed by the caller.
func (q *Factors4) OrderRows() [][]uint16 {
	r := make([][]uint16, q.m)
	for i := range r {
		v := refRow(q, i)
		r[i] = v[:len(v):len(v)]
	}
	return r
}

// OrderPlan translates an existing span plan without changing any visits.
func (p *ScanRefs4) OrderPlan() roworder.Plan {
	v := make([]roworder.Visit, 0, p.left.m)
	for _, s := range p.spans {
		first, last := int(uint16(s)), int(s>>16)
		step := 1
		if first > last {
			step = -1
		}
		for i := first; ; i += step {
			v = append(v, roworder.Visit{Row: i, Start: i == first})
			if i == last {
				break
			}
		}
	}
	if len(p.spans) == 0 {
		for i := range p.left.m {
			v = append(v, roworder.Visit{Row: i, Start: i == 0})
		}
	}
	return roworder.Plan{Visits: v, Reads: int64(p.reads)}
}

func orderHeader(start bool, z refChange) (uint16, int) {
	if start {
		if z.plus >= 32768 {
			return 0xfffe, 1
		}
		return uint16(z.plus), 0
	}
	if z.minus > 127 || z.plus > 255 || z.minus == 127 && z.plus >= 254 {
		return 0xffff, 2
	}
	return 0x8000 | uint16(z.minus<<8|z.plus), 0
}

// OrderReferences checks the supplied visit list and recomputes the read
// count before allocating the stream. Only the packed T factor is retained.
func (q *Factors4) OrderReferences(plan roworder.Plan) (*OrderedRefs4, error) {
	if q == nil || q.parts == nil || q.m <= 0 || q.m > 1<<16 || len(plan.Visits) != q.m || !plan.Visits[0].Start {
		return nil, ErrShape
	}
	p := &OrderedRefs4{left: Factors4{m: q.m, k: q.k, parts: q.parts}}
	seen := make([]bool, q.m)
	var prev []uint16
	var reads, extra int64
	for _, v := range plan.Visits {
		if v.Row < 0 || v.Row >= q.m || seen[v.Row] {
			return nil, ErrShape
		}
		seen[v.Row] = true
		if v.Start {
			prev = nil
			p.starts++
		}
		row := refRow(q, v.Row)
		z := refChanges(prev, row)
		_, more := orderHeader(v.Start, z)
		reads += int64(z.minus + z.plus)
		extra += int64(more)
		prev = row
	}
	if reads != plan.Reads || 2*(reads+extra)+4*int64(q.m)+int64(q.parts.Bytes()) > math.MaxInt {
		return nil, ErrShape
	}
	if q.Classes() == 0 {
		p.starts = 0
		return p, nil
	}
	p.reads = int(reads)
	p.desc = make([]uint32, q.m)
	data := make([]uint16, 0, int(reads+extra))
	for i, v := range plan.Visits {
		if v.Start {
			prev = nil
		}
		row := refRow(q, v.Row)
		z := refChanges(prev, row)
		h, more := orderHeader(v.Start, z)
		p.desc[i] = uint32(v.Row) | uint32(h)<<16
		if more == 2 {
			data = append(data, uint16(z.minus))
		}
		if more > 0 {
			data = append(data, uint16(z.plus))
		}
		data = scanDifference(data, prev, row)
		data = scanDifference(data, row, prev)
		prev = row
	}
	if int64(len(data)) != reads+extra {
		panic("blockdot: inconsistent ordered references")
	}
	p.data = data
	return p, nil
}

// RestoreGo4 is the portable decoder. The arena contains exactly one
// four-lane vector for every incidence class. dst cannot overlap it.
func (p *OrderedRefs4) RestoreGo4(dst, partial []int32) error {
	if p == nil || p.left.parts == nil || len(dst) != 4*p.left.m || len(partial) != 4*p.left.Classes() {
		return ErrShape
	}
	if len(p.desc) == 0 {
		clear(dst)
		return nil
	}
	buf := p.data
	var sum refVec
	for _, d := range p.desc {
		h := uint16(d >> 16)
		drop, add := 0, int(h)
		switch {
		case h < 0x8000:
			sum = refVec{}
		case h == 0xfffe:
			sum = refVec{}
			add = int(buf[0])
			buf = buf[1:]
		case h == 0xffff:
			drop, add = int(buf[0]), int(buf[1])
			buf = buf[2:]
		default:
			drop, add = int(h>>8&127), int(h&255)
		}
		for _, id := range buf[:drop] {
			sum = refSub(sum, refLoad(partial, int(id)))
		}
		buf = buf[drop:]
		for _, id := range buf[:add] {
			sum = refAdd(sum, refLoad(partial, int(id)))
		}
		buf = buf[add:]
		*(*refVec)(dst[4*int(uint16(d)):]) = sum
	}
	return nil
}
