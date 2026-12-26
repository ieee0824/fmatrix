//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func joinTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, add func(string, method4.Plan, error), pack bool) []trial {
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
	for _, name := range []string{"hole8", "wide24", "fixed18", "orbit17", "block17", "lookup17"} {
		specs = append(specs, seriesPlan{name: name, estimate: base, build: func() method4.Plan { return widthPlan(cols, m, k, name, false) }})
	}
	entries := []struct {
		name   string
		layout indexpanel.JoinLayout
	}{
		{"join8", indexpanel.Join8}, {"join16", indexpanel.Join16}, {"expand17", indexpanel.JoinExpanded},
		{"compact17", indexpanel.JoinCompact}, {"join18", indexpanel.Join18}, {"overlay17", indexpanel.JoinShared},
	}
	for _, item := range entries {
		specs = append(specs, seriesPlan{name: item.name, estimate: 16*m + (512 << 10), build: func() method4.Plan {
			return must(indexpanel.PackJoinedHoles(cols, m, k, item.layout))
		}})
	}
	if pack {
		for _, item := range entries {
			if item.layout == indexpanel.JoinExpanded {
				continue
			}
			book, err := indexpanel.NewJoinBook(item.layout)
			if err != nil {
				panic(err)
			}
			specs = append(specs, seriesPlan{name: item.name + "cached", estimate: base, build: func() method4.Plan { return must(book.Pack(cols, m, k)) }})
		}
		for i := range specs {
			s := &specs[i]
			s.ready = s.build()
			s.work = make([]uint32, s.ready.WorkLen4()+1)
		}
		return setupSeriesTrials(p, dst, specs)
	}
	add("dense", dense(), nil)
	direct, err := indexpanel.DirectPositions16(cols, m, k, 16)
	add("direct16", direct, err)
	for _, s := range specs {
		add(s.name, s.build(), nil)
	}
	return nil
}
