//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/method4"
	"fmatrix/internal/orderbench"
	"fmatrix/internal/roworder"
	"fmatrix/internal/single"
)

// All plans are determined by A. One separate copy of TB is shared by
// the reconstruction-only controls. Each full product rebuilds its own.
func orderTrials(p *problem, dst []int32, add func(string, method4.Plan, error)) []trial {
	q, err := blockdot.PackFactors4(p.a, p.m, p.k, blockdot.RightPaired8)
	if err != nil {
		panic(err)
	}
	rows := q.OrderRows()
	g := roworder.Build(rows)
	s, err := orderbench.Prepare(p.a, p.m, p.k, roworder.Fixed(rows, nil, false), g.Optimize(rows, 96, 14).Plan)
	if err != nil {
		panic(err)
	}
	partial, err := q.Partial4(p.b, make([]uint32, q.WorkLen4()))
	if err != nil {
		panic(err)
	}
	dense, err := method4.Prepare("dense", p.a, p.m, p.k)
	add("dense", dense, err)
	var parts []trial
	for i, r := range s.Methods {
		name := orderbench.Names[i]
		add(name, r.Full, nil)
		if r.Part == nil {
			continue
		}
		run := func() {
			if err := r.Part.Restore4(dst, partial); err != nil {
				panic(err)
			}
		}
		check := func() {
			for i, v := range p.want {
				dst[i] = ^v
			}
			run()
			verify(p, dst, 0, "restore-"+name)
		}
		parts = append(parts, trial{method: single.Method{Name: "restore-" + name, Run: run}, check: check, left: r.RefBytes, work: int64(4 * len(partial))})
	}
	return parts
}
