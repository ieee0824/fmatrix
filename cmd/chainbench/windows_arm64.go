//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func windowTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), mode string) []trial {
	m, k := p.m, p.k
	checked := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	specs := []seriesPlan{
		{name: "circle2", build: func() method4.Plan {
			q, err := indexpanel.PackCircle(cols, m, k, 16, true)
			if err != nil {
				panic(err)
			}
			return q.Schedule(1)
		}},
		{name: "radius", build: func() method4.Plan { return checked(indexpanel.PackRadiusVector(cols, m, k, 16)) }},
		{name: "shape4", build: func() method4.Plan { return checked(indexpanel.PackShapes(cols, m, k, 16)) }},
	}
	for i, label := range []string{"win8", "win6", "win4"} {
		specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
			return checked(indexpanel.PackWindow(cols, m, k, 16, 8-2*i))
		}})
	}
	if mode == "row-window-pack" {
		return setupBandTrials(p, dst, specs)
	}
	add("dense", dense(), nil)
	dir, err := indexpanel.DirectPositions16(cols, m, k, 16)
	add("direct16", dir, err)
	local, err := indexpanel.PackQuotaVector(cols, m, k, 16)
	add("local6", local, err)
	for _, s := range specs[:3] {
		add(s.name, s.build(), nil)
	}
	tri, err := indexpanel.PackTriples(cols, m, k, 16, 7)
	add("triple7", tri, err)
	for _, s := range specs[3:] {
		add(s.name, s.build(), nil)
	}
	return nil
}
