//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func widthPlan(cols []byte, m, k int, label string, six bool) method4.Plan {
	switch label {
	case "hole8":
		p, err := indexpanel.PackHoles(cols, m, k, false)
		if err != nil {
			panic(err)
		}
		if six {
			return p.Digits()
		}
		return p
	case "class17", "first17":
		p, err := indexpanel.PackSmallHoles(cols, m, k, label == "first17")
		if err != nil {
			panic(err)
		}
		if six {
			return p.Digits()
		}
		return p
	case "scale7", "scale6":
		p, err := indexpanel.PackScaledHoles(cols, m, k, label == "scale6")
		if err != nil {
			panic(err)
		}
		if six {
			return p.Digits()
		}
		return p
	case "lookup17", "block17":
		build := indexpanel.PackLookupHoles
		if label == "block17" {
			build = indexpanel.PackBlockHoles
		}
		p, err := build(cols, m, k)
		if err != nil {
			panic(err)
		}
		if six {
			return p.Digits()
		}
		return p
	}
	var width int
	switch label {
	case "wide24":
		width = 24
	case "wide20":
		width = 20
	case "wide19":
		width = 19
	case "fixed18":
		width = 18
	case "go17", "orbit17":
		width = 17
	default:
		panic("unrecognized hole width")
	}
	p, err := indexpanel.PackTightHoles(cols, m, k, width)
	if err != nil {
		panic(err)
	}
	if six {
		p = p.Digits()
	}
	if label == "go17" {
		return p.OrbitPortable()
	}
	return p
}

func widthTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
	m, k := p.m, p.k
	if k != 128 || len(cols) != 16*m {
		panic("expected 16 of 128")
	}
	must := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	base := 16*m + (128 << 10)
	specs := []seriesPlan{
		{name: "slimdense", estimate: m*64 + (128 << 10), build: func() method4.Plan { return must(indexpanel.PackActiveDense(cols, m, k, 16)) }},
		{name: "short2", estimate: base, build: func() method4.Plan { return must(indexpanel.PackShortMask(cols, m, k, 2)) }},
	}
	for _, label := range []string{"hole8", "wide24", "wide20", "wide19", "fixed18", "class17", "first17", "go17", "orbit17", "scale7", "scale6", "block17", "lookup17"} {
		if pack && label == "go17" {
			continue
		}
		for _, six := range []bool{false, true} {
			if pack && six {
				continue
			}
			name := label
			if six {
				name += "x6"
				if label == "hole8" {
					name = "hole6"
				}
			}
			specs = append(specs, seriesPlan{name: name, estimate: base, build: func() method4.Plan {
				return widthPlan(cols, m, k, label, six)
			}})
		}
	}
	if pack {
		for i := range specs {
			s := &specs[i]
			s.ready = s.build()
			s.work = make([]uint32, s.ready.WorkLen4()+1)
		}
		return setupSeriesTrials(p, dst, specs)
	}
	add("dense", dense(), nil)
	q, err := indexpanel.DirectPositions16(cols, m, k, 16)
	add("direct16", q, err)
	for _, s := range specs {
		add(s.name, s.build(), nil)
	}
	return nil
}
