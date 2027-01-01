//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type powersMode int

const (
	powersFloat powersMode = iota
	powersShift
	powersGuarded
)

type powersPlan struct {
	*duetPlan
	raw, guard *duetTable
}

func (r *rowData) powersPlan() *powersPlan {
	return &powersPlan{r.duetPlan(), powersTable(false), powersTable(true)}
}
func (p *powersPlan) rightTable(ok bool, mode powersMode) *duetTable {
	if !ok {
		return p.table
	}
	if mode == powersGuarded {
		return p.guard
	}
	return p.raw
}
func (p *powersPlan) runPowers(j int, dst, left, right []float32, ok bool, mode powersMode) (s duetStats) {
	if !ok {
		return p.run(j, dst, left, right, false)
	}
	m, k, h := p.m, p.k, p.h
	single.SGEMM(dst, left, right, m, k, 2*h, k)
	for row := m - 1; row >= 0; row-- {
		raw := dst[row*2*h:][:2*h]
		if row == 0 {
			copy(p.scratch, raw)
			raw = p.scratch
		}
		out := dst[row*5*h:][:5*h]
		switch mode {
		case powersFloat:
			splitPowers(out, raw, h)
		case powersShift:
			splitPowersShift(out, raw, h)
		case powersGuarded:
			if splitPowersGuarded(out, raw, h) {
				p.repair(j, left[row*k:][:k], out, raw, &s)
			}
		default:
			panic("powers mode")
		}
	}
	return
}
func init() { powersMethods = makePowers }

func makePowers(r *rowData) []single.Method {
	w := r.work(r.m)
	ref := r.referenceLoop(w)
	p := r.powersPlan()
	ok := readPowersLeft(w.left, p.left, p.k)
	leftPair := storeRows(r.a, r.m, r.k).five
	var plainB, pairedB [benchpair.Changes][]byte
	var cols, base, raw, guard [benchpair.Changes][]float32
	for j, b := range r.b {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		plainB[j], pairedB[j] = storePlain(b), storeColumns(b, r.k, r.n)
		pre := func(t *duetTable) []float32 {
			x := make([]float32, 2*p.h*p.k)
			t.expandRight(x, p.right[j], p.h)
			return x
		}
		base[j] = pre(p.table)
		raw[j] = pre(p.rightTable(ok, powersFloat))
		guard[j] = pre(p.rightTable(ok, powersGuarded))
	}
	a := w.left[:(p.m+1)/2*p.k]
	b := w.right[:2*p.h*p.k]
	paired := w.right[:p.k*r.n/2]
	variant := func(name string, mode powersMode) single.Method {
		return r.verify(name, w.dst, func(j int) {
			pass := readPowersLeft(w.left, p.left, p.k)
			p.rightTable(pass, mode).expandRight(b, p.right[j], p.h)
			p.runPowers(j, w.dst, w.left, b, pass, mode)
		})
	}
	return []single.Method{
		ref,
		r.verify("cols", w.dst, func(j int) {
			single.SGEMM(w.dst, w.expanded, cols[j], r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("plain5", w.dst, func(j int) {
			readPlain(w.left, p.left)
			readPlain(w.right, plainB[j])
			single.SGEMM(w.dst, w.left, w.right, r.m, r.k, r.n, r.k)
		}),
		r.verify("rows5", w.dst, func(j int) {
			readFive(a, leftPair)
			readPlain(w.right, plainB[j])
			r.product2(w.dst, a, w.right)
		}),
		r.verify("cols5", w.dst, func(j int) {
			readPlain(w.left, p.left)
			readFive(paired, pairedB[j])
			single.SGEMM(w.dst, w.left, paired, r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		r.verify("duet", w.dst, func(j int) {
			readPlain(w.left, p.left)
			p.table.expandRight(b, p.right[j], p.h)
			p.run(j, w.dst, w.left, b, false)
		}),
		r.verify("prepared", w.dst, func(j int) { p.runPowers(j, w.dst, w.expanded, raw[j], ok, powersFloat) }),
		r.verify("preshift", w.dst, func(j int) { p.runPowers(j, w.dst, w.expanded, raw[j], ok, powersShift) }),
		r.verify("preguard", w.dst, func(j int) { p.runPowers(j, w.dst, w.expanded, guard[j], ok, powersGuarded) }),
		r.verify("preduet", w.dst, func(j int) { p.run(j, w.dst, w.expanded, base[j], false) }),
		variant("powers", powersFloat), variant("shift", powersShift), variant("guarded", powersGuarded),
	}
}
