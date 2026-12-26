//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func code16Trials(p *problem, dst []int32, add func(string, method4.Plan, error), pack bool) []trial {
	m, k := p.m, p.k
	must := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	var specs []seriesPlan
	for _, name := range []string{"dense", "csr", "ones-or-csr"} {
		specs = append(specs, seriesPlan{name: name, estimate: 8*m*k + (64 << 10), build: func() method4.Plan { return must(method4.Prepare(name, p.a, m, k)) }})
	}
	// Every competitor, including the variable-width control, starts
	// at the same dense binary input. All inference is inside setup.
	estimate := 64*m + (8 << 10)
	specs = append(specs, seriesPlan{name: "slots", estimate: estimate, build: func() method4.Plan {
		return must(indexpanel.PackCodeSlots(p.a, m, k))
	}})
	for _, trial := range []struct {
		name string
		mode indexpanel.CodeMode
	}{
		{"flat5", indexpanel.CodeFlat},
		{"wide5", indexpanel.CodeWide},
		{"go16", indexpanel.Code16Go},
		{"code16", indexpanel.Code16},
		{"linear16", indexpanel.Code16Linear},
		{"near16", indexpanel.Code16Near},
		{"side16", indexpanel.Code16Side},
		{"bit17", indexpanel.Code17},
		{"bit18", indexpanel.Code18},
		{"byte24", indexpanel.Code24},
	} {
		specs = append(specs, seriesPlan{name: trial.name, estimate: estimate, build: func() method4.Plan {
			return must(indexpanel.PackCode16(p.a, m, k, trial.mode, m/4))
		}})
	}
	if pack {
		for i := range specs {
			s := &specs[i]
			s.ready = s.build()
			s.work = make([]uint32, s.ready.WorkLen4()+1)
		}
		return setupSeriesTrials(p, dst, specs)
	}
	for _, s := range specs {
		add(s.name, s.build(), nil)
	}
	return nil
}
