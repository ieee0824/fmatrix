//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

// Require an optimality certificate from the bounded search on archived
// cases. Arbitrary clients of PackBands can use the fallback as well.
func bandTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), mode string) []trial {
	m, k := p.m, p.k
	if k != 128 || len(cols) != 16*m {
		panic("bands expect 16 positions")
	}
	original := func() method4.Plan {
		x, err := indexpanel.PackCircle(cols, m, k, 16, true)
		if err != nil {
			panic(err)
		}
		return x.Schedule(1)
	}
	specs := []seriesPlan{{name: "circle", build: original}}
	for i, name := range []string{"trim", "radius", "cover"} {
		specs = append(specs, seriesPlan{name: name, build: func() method4.Plan {
			policy := indexpanel.BandPolicy(i)
			x, err := indexpanel.PackBands(cols, m, k, 16, policy)
			if err != nil {
				panic(err)
			}
			if policy == indexpanel.BandCover && !x.Optimal() {
				panic("incomplete band search")
			}
			return x
		}})
	}
	if mode == "row-band-fast" || mode == "row-band-build" {
		fast := func() *indexpanel.Bands {
			q, err := indexpanel.PackRadiusVector(cols, m, k, 16)
			if err != nil {
				panic(err)
			}
			return q
		}
		if mode == "row-band-build" {
			specs = []seriesPlan{specs[0], specs[2], {name: "radius-neon", build: func() method4.Plan { return fast() }}}
		} else {
			q := fast()
			specs = []seriesPlan{specs[0], {name: "radius", build: func() method4.Plan { return q }},
				{name: "wide", build: func() method4.Plan { return &indexpanel.WideBands{Bands: q} }}}
		}
	}
	if mode == "row-fragments" || mode == "row-fragments-pack" {
		if mode == "row-fragments" {
			specs = specs[:1]
		} else {
			specs = nil
		}
		specs = append(specs, seriesPlan{name: "radius", build: func() method4.Plan {
			q, err := indexpanel.PackRadiusVector(cols, m, k, 16)
			if err != nil {
				panic(err)
			}
			return q
		}})
		for i, label := range []string{"part4", "part8", "part16"} {
			specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
				q, err := indexpanel.PackFragments(cols, m, k, 16, 4<<i)
				if err != nil {
					panic(err)
				}
				return q
			}})
		}
	}
	if mode == "row-bands-pack" || mode == "row-band-build" || mode == "row-fragments-pack" {
		return setupBandTrials(p, dst, specs)
	}
	add("dense", dense(), nil)
	dir, err := indexpanel.DirectPositions16(cols, m, k, 16)
	add("direct16", dir, err)
	local, err := indexpanel.PackQuotaVector(cols, m, k, 16)
	add("local6", local, err)
	add("circle2", original(), nil)
	for _, s := range specs[1:] {
		add(s.name, s.build(), nil)
	}
	return nil
}

func setupBandTrials(p *problem, dst []int32, specs []seriesPlan) []trial {
	for i := range specs {
		s := &specs[i]
		s.ready = s.build()
		s.work = make([]uint32, s.ready.WorkLen4()+1)
		s.estimate = p.m*16 + (128 << 10)
	}
	return setupSeriesTrials(p, dst, specs)
}

func intervalTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), mode string) []trial {
	m, k := p.m, p.k
	specs := []seriesPlan{{name: "part4", build: func() method4.Plan {
		q, err := indexpanel.PackFragments(cols, m, k, 16, 4)
		if err != nil {
			panic(err)
		}
		return q
	}}}
	for i, label := range []string{"free4", "short4", "exact4"} {
		specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
			q, err := indexpanel.PackIntervals(cols, m, k, 16, indexpanel.IntervalMode(i))
			if err != nil {
				panic(err)
			}
			return q
		}})
	}
	switch mode {
	case "row-shapes", "row-shape-grid", "row-shape-pack":
		specs = append(specs, seriesPlan{name: "shape4", build: func() method4.Plan {
			q, err := indexpanel.PackShapes(cols, m, k, 16)
			if err != nil {
				panic(err)
			}
			return q
		}})
	}
	if mode == "row-interval-pack" || mode == "row-shape-pack" {
		return setupBandTrials(p, dst, specs)
	}
	add("dense", dense(), nil)
	dir, err := indexpanel.DirectPositions16(cols, m, k, 16)
	add("direct16", dir, err)
	local, err := indexpanel.PackQuotaVector(cols, m, k, 16)
	add("local6", local, err)
	for _, s := range specs {
		add(s.name, s.build(), nil)
	}
	return nil
}
