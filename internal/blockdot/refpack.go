//go:build armprobe || chainbench

package blockdot

// A compact execution program for the binary incidence factor P. It holds
// the same packed T, but never retains the original reference table as
// well as a new stream. See docs/REFPACK.md for the recurrences.
type RefPack4 struct {
	left    Factors4
	program []byte
	format  byte
	width   uint8
	// Neither count can exceed the number of input pairs. PackFactors4
	// admits no more than MaxUint32 input coefficients.
	reads, adds uint32
}

const (
	refRaw byte = iota
	refByteRows
	refProgram
)

const (
	refLiteral byte = iota
	refGap
	refEdit
	refRepeat
	refRise
	refFall
	refStrip
	refSeed
)

// Counts are 0..65536; row spans are 1..65536. A long count is nonzero,
// so both can be stored as value minus one in two bytes.
func refHeaderBytes(n int) int {
	if n < 31 {
		return 1
	}
	return 3
}

type refCost struct{ size, reads, adds int }

func (c refCost) better(d refCost) bool {
	if c.size != d.size {
		return c.size < d.size
	}
	if c.reads != d.reads {
		return c.reads < d.reads
	}
	return c.adds < d.adds
}

func (c refCost) plus(d refCost) refCost {
	return refCost{c.size + d.size, c.reads + d.reads, c.adds + d.adds}
}

type refDecision struct {
	last uint16 // relative run length minus one
	op   byte
}

type refCandidate struct {
	refCost
	refDecision
}

func refPick(best *refCandidate, x refCandidate) {
	if x.refCost.better(best.refCost) {
		*best = x
	}
}

// Added and removed sets are disjoint and have unique members in every
// row. A one-for-one replacement identifies the moving term of a strip.
type refChange struct {
	minus, plus int
	drop, take  uint16
}

func refChanges(old, cur []uint16) (z refChange) {
	for len(old) > 0 || len(cur) > 0 {
		switch {
		case len(cur) == 0 || len(old) > 0 && old[0] < cur[0]:
			z.minus++
			z.drop, old = old[0], old[1:]
		case len(old) == 0 || cur[0] < old[0]:
			z.plus++
			z.take, cur = cur[0], cur[1:]
		default:
			old, cur = old[1:], cur[1:]
		}
	}
	return
}

func (z refChange) step(degree int) (byte, int) {
	if z.plus == 1 && z.minus == 0 {
		return refRise, int(z.take)
	}
	if z.minus == 1 && z.plus == 0 && degree >= 2 {
		return refFall, int(z.drop)
	}
	return 0, 0
}

func refRow(q *Factors4, i int) []uint16 {
	if i < 0 {
		return nil
	}
	if q.ends == nil {
		return q.ids[i*q.degree : (i+1)*q.degree]
	}
	start := uint32(0)
	if i > 0 {
		start = q.ends[i-1]
	}
	return q.ids[start:q.ends[i]]
}

func refLiteralPlan(ids []uint16, w int) refCandidate {
	n := len(ids)
	x := refCandidate{refCost: refCost{refHeaderBytes(n) + w*n, n, max(0, n-1)}}
	if n >= 2 && w == 2 {
		for j := 1; j < n; j++ {
			if ids[j]-ids[j-1] > 256 {
				return x
			}
		}
		x.op = refGap
		x.size -= n - 1
	}
	return x
}

// For each span, either it has the minimum length, or its suffix is a
// span of the same kind. Extending such a suffix changes its read and
// add counts by constants independent of its end, and takes no bytes.
// The three saved candidates therefore suffice for all possible ends.
func refPlan(q *Factors4, w int, decisions []refDecision) (refCost, refCost) {
	var next, after, raw refCost
	raw.size = 2*len(q.ids) + 4*len(q.ends)
	var following refChange
	var nextStep byte
	var nextID, nextStride int
	var repeat, step, strip refCandidate
	var stripDrop uint16
	var stripStride int
	for i := q.m - 1; i >= 0; i-- {
		cur := refRow(q, i)
		d := len(cur)
		raw.reads += d
		raw.adds += max(0, d-1)
		z := refChanges(refRow(q, i-1), cur)
		best := refLiteralPlan(cur, w)
		best.refCost = best.plus(next)
		edits := z.plus + z.minus
		if edits <= max(0, d-1) {
			size := refHeaderBytes(z.minus) + refHeaderBytes(z.plus) + w*edits
			x := refCandidate{next.plus(refCost{size, edits, edits}), refDecision{0, refEdit}}
			refPick(&best, x)
		}

		if edits == 0 {
			x := refCandidate{next.plus(refCost{size: 3}), refDecision{0, refRepeat}}
			if repeat.op == refRepeat {
				repeat.last++
				refPick(&x, repeat)
			}
			repeat = x
			refPick(&best, x)
		} else {
			repeat = refCandidate{}
		}

		dir, u := z.step(d)
		if dir != 0 && dir == nextStep {
			// The first addition after an empty row is a load, not an add.
			op, first := dir, 1
			if d == 1 {
				op, first = refSeed, 0
			}
			x := refCandidate{after.plus(refCost{3 + 2*w, 2, first + 1}), refDecision{1, op}}
			if step.op != 0 && nextID-u == nextStride {
				step.last++
				step.reads++
				step.adds += first
				step.op = op
				refPick(&x, step)
			}
			step = x
			refPick(&best, x)
		} else {
			step = refCandidate{}
		}
		nextStep, nextID, nextStride = dir, u, nextID-u

		// following is the transition from i to i+1 (not i-1 to i).
		if following.minus == 1 && following.plus == 1 {
			fixed := d - 1
			extra := 0
			if fixed > 0 {
				extra = 1
			}
			x := refCandidate{after.plus(refCost{refHeaderBytes(fixed) + 2 + w*(fixed+2),
				fixed + 2, max(0, fixed-1) + 2*extra}), refDecision{1, refStrip}}
			if strip.op == refStrip && following.take == stripDrop &&
				int(following.take)-int(following.drop) == stripStride {
				strip.last++
				strip.reads++
				strip.adds += extra
				refPick(&x, strip)
			}
			strip = x
			stripDrop, stripStride = following.drop, int(following.take)-int(following.drop)
			refPick(&best, x)
		} else {
			strip = refCandidate{}
		}
		decisions[i] = best.refDecision
		following = z
		after, next = next, best.refCost
	}
	return next, raw
}

func refAppend16(dst []byte, n int) []byte {
	return append(dst, byte(n), byte(n>>8))
}

func refHeader(dst []byte, op byte, n int) []byte {
	dst = append(dst, op|byte(min(31, n)<<3))
	if n >= 31 {
		dst = refAppend16(dst, n-1)
	}
	return dst
}

func refPut(dst []byte, id uint16, w int) []byte {
	if w == 1 {
		return append(dst, byte(id))
	}
	return refAppend16(dst, int(id))
}

func refExcept(dst []byte, x, y []uint16, w int) []byte {
	for _, u := range x {
		for len(y) > 0 && y[0] < u {
			y = y[1:]
		}
		if len(y) == 0 || y[0] != u {
			dst = refPut(dst, u, w)
		}
	}
	return dst
}

func refEncode(out []byte, q *Factors4, plan []refDecision, w int) []byte {
	for i := 0; i < q.m; {
		choice := plan[i]
		op := choice.op
		row := refRow(q, i)
		switch op {
		case refLiteral, refGap:
			out = refHeader(out, op, len(row))
			for j, u := range row {
				if op == refGap && j > 0 {
					out = append(out, byte(u-row[j-1]-1))
				} else {
					out = refPut(out, u, w)
				}
			}
		case refEdit:
			old := refRow(q, i-1)
			z := refChanges(old, row)
			out = refHeader(out, op, z.minus)
			out = refHeader(out, 0, z.plus)
			out = refExcept(out, old, row, w)
			out = refExcept(out, row, old, w)
		case refRepeat:
			out = refAppend16(append(out, op), int(choice.last))
		case refRise, refFall, refSeed:
			out = refAppend16(append(out, op), int(choice.last))
			for j := i; j <= i+1; j++ {
				z := refChanges(refRow(q, j-1), refRow(q, j))
				id := z.take
				if op == refFall {
					id = z.drop
				}
				out = refPut(out, id, w)
			}
		case refStrip:
			z := refChanges(row, refRow(q, i+1))
			out = refAppend16(refHeader(out, op, len(row)-1), int(choice.last))
			out = refPut(refPut(out, z.drop, w), z.take, w)
			for _, u := range row {
				if u != z.drop {
					out = refPut(out, u, w)
				}
			}
		}
		i += int(choice.last) + 1
	}
	return out
}

// PackReferences compiles P while preserving the packed class rows T.
// The returned plan can outlive q; keep only the new plan to reclaim P.
func (q *Factors4) PackReferences() *RefPack4 {
	if q == nil || q.parts == nil {
		return nil
	}
	w := 2
	if q.Classes() <= 256 {
		w = 1
	}
	p := &RefPack4{left: *q, width: uint8(w)}
	plan := make([]refDecision, q.m)
	compact, raw := refPlan(q, w, plan)
	if w == 1 && q.ends == nil && len(q.ids) > 0 {
		raw.size = len(q.ids)
		p.format = refByteRows
	}
	if compact.better(raw) {
		p.format = refProgram
		p.program = refEncode(make([]byte, 0, compact.size), q, plan, w)
		if len(p.program) != compact.size {
			panic("blockdot: reference program size")
		}
		p.reads, p.adds = uint32(compact.reads), uint32(compact.adds)
	} else {
		p.reads, p.adds = uint32(raw.reads), uint32(raw.adds)
		if p.format == refByteRows {
			p.program = make([]byte, len(q.ids))
			for i, id := range q.ids {
				p.program[i] = byte(id)
			}
		}
	}
	if p.format != refRaw {
		p.left.ids, p.left.ends = nil, nil
	}
	return p
}

func (p *RefPack4) Bytes() int          { return p.left.Bytes() + len(p.program) }
func (p *RefPack4) WorkLen4() int       { return p.left.WorkLen4() }
func (p *RefPack4) Classes() int        { return p.left.Classes() }
func (p *RefPack4) Groups() int         { return p.left.Groups() }
func (p *RefPack4) Records() int        { return p.left.Records() }
func (p *RefPack4) PartialReads() int   { return int(p.reads) }
func (p *RefPack4) VectorAdds() int     { return int(p.adds) }
func (p *RefPack4) ReferenceBytes() int { return p.Bytes() - p.left.parts.Bytes() }
