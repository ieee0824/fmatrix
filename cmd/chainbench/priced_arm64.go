//go:build chainbench && !purego

package main

import "fmatrix/internal/method4"

func pricedTrials(p *problem, dst []int32, add func(string, method4.Plan, error), pack bool) []trial {
	var specs []seriesPlan
	for id, name := range method4.PricedNames {
		build := func() method4.Plan {
			q, e := method4.PreparePriced(id, p.a, p.m, p.k)
			if e != nil {
				panic(e)
			}
			return q
		}
		q := build()
		if !pack {
			add(name, q, nil)
			continue
		}
		est := 8*p.m*p.k + (64 << 10)
		if id == 0 {
			est = denseBindingEstimate(p, est)
		}
		if id >= 2 {
			est = 128*p.m + (128 << 10)
		}
		// The suffix indexes exist only while packing. Use a larger
		// bound for retaining multiple conversions in a timed batch.
		if id >= 6 {
			est = 1024*p.m + (128 << 10)
		}
		if id >= 11 {
			est = 1536*p.m + (128 << 10)
		}
		specs = append(specs, seriesPlan{name: name, estimate: est, build: build, ready: q, work: make([]uint32, q.WorkLen4()+1)})
	}
	if pack {
		return setupSeriesTrials(p, dst, specs)
	}
	return nil
}
