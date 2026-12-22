//go:build benchcontrol

package main

import "fmatrix/lowbit"

func init() {
	conventionalTiles = (*lowbit.TileLeft).ConventionalTile
	controls = extraction
	withLanes = (*lowbit.Left).CompressLanes
	rankIndex = (*lowbit.IndexedLeft).MulRankIndex
	referenceIndex = (*lowbit.IndexedLeft).ReferenceIndex
	goIndex = (*lowbit.IndexedLeft).MulGoIndex
	goDecode = func(e *lowbit.EntropyLeft, c []int32, b *lowbit.Right, work []int8) error {
		return e.MulGoDecode(c, b, work)
	}
}

func extraction(p *trial, l *lowbit.Left, r []*lowbit.Right) {
	if p.n == 1 {
		p.integer("tail", size{l.Bytes(), int64(p.k), 0}, func(i int) error { return l.MulScalarTail(p.c, p.rhs(i)) })
	}
	p.integer("serial", size{l.Bytes(), r[0].Bytes(), 0}, func(i int) error { return l.MulSerial(p.c, r[i]) })
	if !p.wantMethod("scaled") && !p.wantMethod("shift") && !p.wantMethod("expand") {
		return
	}
	x, err := l.Conventional()
	if err != nil {
		panic(err)
	}
	s := size{x.Bytes(), r[0].Bytes(), 0}
	p.integer("shift", s, func(i int) error { return x.Mul(p.c, r[i], false) })
	p.integer("scaled", s, func(i int) error { return x.Mul(p.c, r[i], true) })
	if p.wantMethod("expand") {
		work := make([]int8, x.WorkBytes())
		s.scratch = int64(len(work))
		p.integer("expand", s, func(i int) error { return x.ExpandMul(p.c, r[i], work) })
	}
}
