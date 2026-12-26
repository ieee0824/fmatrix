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
	offsets := mode == "row-offsets" || mode == "row-offset-pack"
	if mode == "row-rivals" || mode == "row-rival-pack" || offsets {
		specs = specs[1:]
		fold := func(label string, q int, direct bool) {
			specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
				return checked(indexpanel.PackFold(cols, m, k, 16, q, direct))
			}})
		}
		fold("block8", 0, false)
		for i, label := range []string{"zip4", "carry4"} {
			specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
				return checked(indexpanel.PackZip(cols, m, k, 16, i == 1))
			}})
		}
		fold("fold3", 3, false)
		fold("fold4", 4, false)
		fold("fold5", 5, false)
		fold("rank6", 4, true)
		if offsets {
			byName := make(map[string]seriesPlan, len(specs))
			for _, spec := range specs {
				byName[spec.name] = spec
			}
			specs = nil
			for _, label := range []string{"shape4", "win6", "carry4", "block8", "fold3", "fold4", "fold5", "rank6"} {
				specs = append(specs, byName[label])
			}
			for i, label := range []string{"stride7", "stride9", "stride5", "rank5", "rank5pad"} {
				specs = append(specs, seriesPlan{name: label, build: func() method4.Plan {
					return checked(indexpanel.PackOffsets(cols, m, k, 16, indexpanel.OffsetMode(i)))
				}})
			}
		}
		if mode == "row-rival-pack" || mode == "row-offset-pack" {
			return setupBandTrials(p, dst, specs)
		}
		add("dense", dense(), nil)
		dir, err := indexpanel.DirectPositions16(cols, m, k, 16)
		add("direct16", dir, err)
		for _, s := range specs {
			add(s.name, s.build(), nil)
		}
		return nil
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
