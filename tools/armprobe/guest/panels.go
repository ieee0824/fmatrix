//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/corner"
	"fmatrix/tools/armprobe/wire"
)

func panelWidth(which int) int {
	if which == wire.Visit48 {
		return 48
	}
	return 24 << (which - wire.Panel24)
}

func (j *job) panel(which int, dst []int64) (metrics, bool) {
	var result metrics
	if j.held == nil {
		return result, false
	}
	limit := panelWidth(which)
	l := j.held.panels[which-wire.Panel24]
	lo := allocated()
	var right *corner.Panels
	start()
	s, err := corner.PrepareRightStream(j.b)
	if err == nil {
		right, err = s.Split(limit)
	}
	end()
	if err != nil {
		return result, false
	}
	result.side[1], result.space[1] = uint32(right.Bytes()), allocated()-lo
	before := allocated()
	start()
	p, err := corner.JoinPanels(l, right)
	end()
	if err != nil || allocated() != before {
		return result, false
	}
	nw, nz := p.WorkLen()
	ns := 0
	if which == wire.Visit48 {
		ns = p.VisitLen()
	}
	result.retained, result.work = uint32(p.Bytes()), uint32(p.WorkBytes()+8*int64(ns))
	if result.work > wire.MaxWork {
		return result, false
	}
	w := region[corner.WordSlot](workAddr, nw)
	sums := region[int64](workAddr+uintptr(32*nw), ns)
	z := region[uint32](workAddr+uintptr(32*nw+8*ns), nz)
	guard := region[uint32](workAddr, int(result.work/4)+1)
	for i := range guard {
		guard[i] = 0xa5a5a5a5
	}
	if which == wire.Visit48 {
		n := j.n
		collect := func(row, col int, x []int64) error {
			base := row*n + col
			copy(dst[base:base+len(x)], x)
			return nil
		}
		start()
		err = p.Visit(w, z, sums, collect)
		end()
	} else {
		start()
		err = p.Mul(dst, w, z)
		end()
	}
	return result, err == nil && allocated() == before && guard[len(guard)-1] == 0xa5a5a5a5
}
