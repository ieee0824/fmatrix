//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/single"
)

func schedules(p *problem, dst []int32, extended bool) []trial {
	if p.n != 4 || p.count != 1 {
		panic("core requires one four-column product")
	}
	q, err := blockdot.PackChain4(p.a, p.m, p.k, false, false)
	if err != nil {
		panic(err)
	}
	w := make([]uint32, q.WorkLen4())
	if err = q.Right4(p.b, w); err != nil {
		panic(err)
	}
	all, groups, err := q.BenchSchedules4(dst, w)
	if err != nil {
		panic(err)
	}
	var ts []trial
	names := []string{"serial", "renamed", "staged", "paired", "ahead"}
	if extended {
		names = append(names, "stride", "scaled", "split", "extract")
	}
	for _, name := range names {
		f := all[name]
		check := func() {
			for j, v := range p.expected(0) {
				dst[j] = ^v
			}
			f()
			verify(p, dst, 0, name)
		}
		ts = append(ts, trial{method: single.Method{Name: name, Run: f}, check: check, left: q.Bytes(), work: int64(4 * len(w)), groups: groups})
	}
	return ts
}
