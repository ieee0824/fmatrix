//go:build armprobe || chainbench

package blockdot

import "math"

// ScanRefs4 applies a partition of the rows of P. Each interval can be
// traversed in either direction without reading the destination. The
// class rows T and right workspace are identical to those of Factors4.
type ScanRefs4 struct {
	left  Factors4 // borrows only T, discards the index of P
	spans []uint32 // starting row in low half, final row in high half
	code  []uint16
	reads int
}

func (p *ScanRefs4) Bytes() int          { return p.left.parts.Bytes() + p.ReferenceBytes() }
func (p *ScanRefs4) ReferenceBytes() int { return 4*len(p.spans) + 2*len(p.code) }
func (p *ScanRefs4) WorkLen4() int       { return p.left.WorkLen4() }
func (p *ScanRefs4) Reads() int          { return p.reads }
func (p *ScanRefs4) Spans() int          { return len(p.spans) }
func (p *ScanRefs4) Reversed() int {
	n := 0
	for _, s := range p.spans {
		if uint16(s) > uint16(s>>16) {
			n++
		}
	}
	return n
}

// Measure 16-bit words, breaking ties by the number of reads then spans.
// Prefix offsets can be negative and the sum can exceed a 32-bit int.
type scanCost struct{ words, reads, spans int64 }

func (x scanCost) less(y scanCost) bool {
	if x.words != y.words {
		return x.words < y.words
	}
	if x.reads != y.reads {
		return x.reads < y.reads
	}
	return x.spans < y.spans
}
func (x scanCost) add(y scanCost) scanCost {
	return scanCost{x.words + y.words, x.reads + y.reads, x.spans + y.spans}
}
func (x scanCost) sub(y scanCost) scanCost {
	return scanCost{x.words - y.words, x.reads - y.reads, x.spans - y.spans}
}

func scanWide(z refChange) bool {
	return z.minus > 255 || z.plus > 255 || (z.minus == 255 && z.plus == 255)
}

// The common one-word header per row is excluded here. Edge costs are
// symmetric. The orientation determines only the starting degree.
// For prefix r maintain the minimum of F[l]-E[l]+degree[l] for a forward
// span [l,r], and F[l]-E[l] for a backward one. See the experiment note.
func scanPlan(q *Factors4, both, packed bool, choice []uint32) scanCost {
	var f, edge, forward, backward scanCost
	var l, b int
	var prev []uint16
	fee := scanCost{spans: 1}
	if packed {
		fee.words = 2
	}
	for r := range q.m {
		row := refRow(q, r)
		if r > 0 {
			diff := refChanges(prev, row)
			delta := int64(diff.minus + diff.plus)
			edge.reads += delta
			edge.words += delta
			if packed && scanWide(diff) {
				edge.words += 2
			}
		}
		d := scanCost{int64(len(row)), int64(len(row)), 0}
		base := f.sub(edge)
		if u := base.add(d); r == 0 || u.less(forward) {
			forward, l = u, r
		}
		if both && (r == 0 || base.less(backward)) {
			backward, b = base, r
		}
		best := forward
		choice[r] = uint32(l) | uint32(r)<<16
		if u := backward.add(d); both && u.less(best) {
			best = u
			choice[r] = uint32(r) | uint32(b)<<16
		}
		f = best.add(edge).add(fee)
		prev = row
	}
	return f
}

func scanDifference(out, x, y []uint16) []uint16 {
	for _, v := range x {
		for len(y) > 0 && y[0] < v {
			y = y[1:]
		}
		if len(y) == 0 || y[0] != v {
			out = append(out, v)
		}
	}
	return out
}

func scanProgram(q *Factors4, spans []uint32, buf []uint16) []uint16 {
	for _, s := range spans {
		first, last := int(uint16(s)), int(s>>16)
		step := 1
		if first > last {
			step = -1
		}
		prev := refRow(q, first)
		buf = append(buf, uint16(len(prev)))
		buf = append(buf, prev...)
		for i := first; i != last; {
			i += step
			row := refRow(q, i)
			diff := refChanges(prev, row)
			if scanWide(diff) {
				buf = append(buf, 0xffff, uint16(diff.minus), uint16(diff.plus))
			} else {
				buf = append(buf, uint16(diff.minus|diff.plus<<8))
			}
			buf = scanDifference(buf, prev, row)
			buf = scanDifference(buf, row, prev)
			prev = row
		}
	}
	return buf
}

// ScanReferences minimizes stored bytes within this scan grammar. The
// output can be kept independently of the Factors4 reference table.
// No row of PackFactors4 can contain more than k/2 <= 65534 classes.
func (q *Factors4) ScanReferences(both bool) (*ScanRefs4, error) {
	if q == nil || q.parts == nil || q.m <= 0 || q.m > 1<<16 {
		return nil, ErrShape
	}
	p := &ScanRefs4{left: Factors4{m: q.m, k: q.k, parts: q.parts}}
	if q.Classes() == 0 {
		return p, nil
	}
	path := make([]uint32, q.m)
	f := scanPlan(q, both, true, path)
	words := f.words + int64(q.m)
	if words > int64((math.MaxInt-q.parts.Bytes())/2) {
		return nil, ErrShape
	}
	p.reads = int(f.reads)
	p.spans = make([]uint32, int(f.spans))
	end := q.m - 1
	for j := len(p.spans) - 1; j >= 0; j-- {
		s := path[end]
		p.spans[j] = s
		end = min(int(uint16(s)), int(s>>16)) - 1
	}
	n := int(words) - 2*len(p.spans)
	p.code = scanProgram(q, p.spans, make([]uint16, 0, n))
	if end != -1 || len(p.code) != n {
		panic("blockdot: inconsistent scan plan")
	}
	return p, nil
}

// Independent of T's kernel. Read each adjacent change once. Subtract
// the dropped terms first to stay within a single row's signed range.
func (p *ScanRefs4) restore(dst, partial []int32) {
	code := p.code
	for _, s := range p.spans {
		i, last := int(uint16(s)), int(s>>16)
		step := 1
		if i > last {
			step = -1
		}
		add := int(code[0])
		code = code[1:]
		var v refVec
		for {
			for _, u := range code[:add] {
				v = refAdd(v, refLoad(partial, int(u)))
			}
			code = code[add:]
			*(*refVec)(dst[4*i:]) = v
			if i == last {
				break
			}
			i += step
			h := code[0]
			code = code[1:]
			n := int(h & 255)
			add = int(h >> 8)
			if h == 0xffff {
				n, add = int(code[0]), int(code[1])
				code = code[2:]
			}
			for _, u := range code[:n] {
				v = refSub(v, refLoad(partial, int(u)))
			}
			code = code[n:]
		}
	}
}
