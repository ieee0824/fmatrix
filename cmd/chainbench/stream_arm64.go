//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

// The input to every retagging is the same precomputed source. The timed
// conversion produces a complete immutable plan, never an offset into the
// old image. A fallback has no table and shares its immutable direct plan.
func streamTrials(p *problem, dst []int32, add func(string, method4.Plan, error), pack bool) []trial {
	src, err := indexpanel.PackDualInside(p.a, p.m, p.k, indexpanel.AxisMin)
	if err != nil {
		panic(err)
	}
	var specs []seriesPlan
	for id, name := range method4.StreamNames {
		if id < method4.StreamControls {
			if !pack {
				if name == "dual-i" {
					add(name, src, nil)
					continue
				}
				v, e := method4.PrepareStream(id, p.a, p.m, p.k)
				add(name, v, e)
			}
			continue
		}
		build := func() method4.Plan {
			v, e := method4.RewriteStream(id, src)
			if e != nil {
				panic(e)
			}
			return v
		}
		v := build()
		if !pack {
			add(name, v, nil)
			continue
		}
		estimate := 4*src.Bytes() + (4 << 10)
		if !src.Encoded() {
			estimate = 128
		}
		specs = append(specs, seriesPlan{name: name, estimate: estimate, build: build, ready: v,
			work: make([]uint32, v.WorkLen4()+1)})
	}
	if !pack {
		return nil
	}
	return setupSeriesTrials(p, dst, specs)
}
