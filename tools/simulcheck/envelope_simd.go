//go:build goexperiment.simd

package main

import (
	"math/bits"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { envelopeMethods = makeEnvelope }

type envelopeMode int

const (
	envelopeSeparate envelopeMode = iota // original three guards, overwrite high
	envelopeFixed                        // one guard, same 256-column boundary
	envelopeWhole                        // one guard per whole row
	envelopeChosen                       // length from the conditional tails
	envelopeMarks                        // 16-column strided sets
)

func (t envelopeRow) width(mode envelopeMode, n int) int {
	switch mode {
	case envelopeWhole:
		return n
	case envelopeMarks:
		return 16
	case envelopeChosen:
		return t.span
	default:
		return 256
	}
}

func (p *envelopePlan) marked(t envelopeRow, lo, mid, hi []float32, j int, st *envelopeStats) {
	for pos := 0; pos < len(hi); {
		var marks [16]uint32
		n, w := splitMarks(lo[pos:], mid[pos:], hi[pos:], t.radix, t.full, &marks)
		width := w * 16
		count := (n + width - 1) / width
		st.blocks += n/width*w + min(n%width, w)
		for lane, mask := range marks[:w] {
			for mask != 0 {
				tile := count - 1 - bits.TrailingZeros32(mask)
				first, last := pos+tile*width+lane, min(pos+n, pos+(tile+1)*width)
				p.recover(t, lo[first:last], mid[first:last], hi[first:last], j, first, w, st)
				mask &= mask - 1
			}
		}
		pos += n
	}
}

func (p *envelopePlan) run(r *rowData, w *rowWork, j int, mode envelopeMode) (st envelopeStats) {
	if len(p.groups) == 0 {
		st.fallback = true
		r.product2(w.dst, w.pair, w.b[j])
		return
	}
	n := p.n
	plane := len(p.groups) * n
	top := w.dst[2*plane : 3*plane]
	single.SGEMM(top, p.left, w.b[j], len(p.groups), r.k, n, r.k)
	for i, t := range p.groups {
		off := i * n
		lo, mid, hi := w.dst[off:][:n], w.dst[off+plane:][:n], top[off:][:n]
		if mode == envelopeMarks {
			p.marked(t, lo, mid, hi, j, &st)
			continue
		}
		width := t.width(mode, n)
		for pos := 0; pos < n; pos += width {
			end := min(n, pos+width)
			x, y, z := lo[pos:end], mid[pos:end], hi[pos:end]
			var bad bool
			if mode == envelopeSeparate {
				bad = splitMargin(x, y, z, z, t.radix, t.limits.low+1, t.limits.mid+1, t.limits.raw)
			} else {
				bad = splitEnvelope(x, y, z, z, t.radix, t.full)
			}
			st.blocks++
			if bad {
				p.recover(t, x, y, z, j, pos, 1, &st)
			}
		}
	}
	return
}

func makeEnvelope(r *rowData) []single.Method {
	w := r.tripleWork()
	ref := r.referenceLoop(w)
	masks := r.supports()
	fit := r.parityPlan(true)
	margin := r.margin(masks, false)
	plan := margin.overwrite(r.k, r.n)
	var cols [benchpair.Changes][]float32
	for j := range cols {
		cols[j] = axisFold(w.b[j], r.k, r.n)
	}
	variant := func(name string, mode envelopeMode) single.Method {
		return r.verify(name, w.dst, func(j int) { plan.run(r, w, j, mode) })
	}
	return []single.Method{
		ref,
		r.verify("two", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, (r.n+1)/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("fit", w.dst, func(j int) { fit.run(r, w, j, false) }),
		r.verify("margin", w.dst, func(j int) { margin.run(r, w, j) }),
		variant("alias", envelopeSeparate),
		variant("caps", envelopeFixed),
		variant("whole", envelopeWhole),
		variant("envelope", envelopeChosen),
		variant("marks", envelopeMarks),
	}
}
