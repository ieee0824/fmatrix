//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type roomMode int

const (
	roomVariable roomMode = iota
	roomUniform
	roomStatic
	roomOutside
	roomSingle
)

// A single allocation for the output is sufficient in the first
// three modes. The last two keep the transformed inputs elsewhere.
func (p *roomPlan) runRoom(dst, left, right []float32, j int, mode roomMode) (s roomStats) {
	m, k, n, l := p.m, p.k, p.n, p.l
	dst = dst[:m*n]
	inside := mode <= roomStatic
	if inside {
		right = dst[: k*l : k*l]
	} else {
		right = right[: k*l : k*l]
	}
	p.rightPanel(right, j)
	capRows := m
	if mode == roomUniform {
		capRows = p.uniformRows
	}
	end := m * n
	for r := m; r > 0; {
		rows := p.next(r, mode == roomStatic, capRows)
		if mode == roomSingle {
			rows = m
		}
		start := end - rows*l
		var a []float32
		if inside {
			a = dst[k*l : start : start]
			a = a[: rows*k : rows*k]
		} else {
			a = left[: rows*k : rows*k]
		}
		readRoomPanel(a, p.left, (r-rows)*k)
		single.SGEMM(dst[start:end:end], a, right, rows, k, l, k)
		s.calls++
		s.peak = max(s.peak, rows)
		r -= rows
		end = start
	}
	for i := range m {
		buf := dst[end+i*l:][:l]
		out := dst[i*n:][:n]
		// In the last row buf is exactly out[3*h:5*h]. Each lane
		// loads both sources before writing either of those positions.
		if splitLadder2(p.rule, out, buf, k) {
			p.fix(j, i, out, &s)
		}
	}
	return
}

func init() { roomMethods = makeRoom }

func makeRoom(r *rowData) []single.Method {
	w := r.work(r.m)
	ref := r.referenceLoop(w)
	p := r.roomPlan()
	rows := storeRows(r.a, r.m, r.k).five
	var plain, paired [benchpair.Changes][]byte
	for i, b := range r.b {
		plain[i] = storePlain(b)
		paired[i] = storeColumns(b, r.k, r.n)
	}
	variant := func(name string, mode roomMode) single.Method {
		return r.verify(name, w.dst, func(j int) {
			if mode <= roomStatic {
				p.runRoom(w.dst, nil, nil, j, mode)
			} else {
				p.runRoom(w.dst, w.left, w.right, j, mode)
			}
		})
	}
	return []single.Method{
		ref,
		r.verify("plain5", w.dst, func(j int) {
			readPlain(w.left, p.left)
			readPlain(w.right, plain[j])
			single.SGEMM(w.dst, w.left, w.right, r.m, r.k, r.n, r.k)
		}),
		r.verify("rows5", w.dst, func(j int) {
			a := w.left[:r.m/2*r.k]
			readFive(a, rows)
			readPlain(w.right, plain[j])
			r.product2(w.dst, a, w.right)
		}),
		r.verify("cols5", w.dst, func(j int) {
			b := w.right[:r.k*r.n/2]
			readPlain(w.left, p.left)
			readFive(b, paired[j])
			single.SGEMM(w.dst, w.left, b, r.m, r.k, r.n/2, r.k)
			unfoldColumns(w.dst, r.m, r.n)
		}),
		variant("room", roomVariable), variant("uniform", roomUniform), variant("static", roomStatic),
		variant("outside", roomOutside), variant("single", roomSingle),
	}
}
