//go:build chainbench && !purego

package main

import (
	"strings"

	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func lineageTrials(p *problem, dst []int32, add func(string, method4.Plan, error), pack bool) []trial {
	m, k := p.m, p.k
	must := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	var specs []seriesPlan
	for _, name := range []string{"dense", "direct8", "panel-byte", "panel-four"} {
		specs = append(specs, seriesPlan{name: name, estimate: 8*m*k + (64 << 10), build: func() method4.Plan {
			switch name {
			case "direct8":
				return must(indexpanel.PackDirect(p.a, m, k))
			case "panel-four":
				return must(indexpanel.Pack(p.a, m, k, indexpanel.Minimum))
			case "panel-byte":
				return must(indexpanel.Pack(p.a, m, k, indexpanel.Bytes))
			default:
				return must(method4.Prepare(name, p.a, m, k))
			}
		}})
	}
	// Keep the partition search and all structural transforms inside
	// setup. Only the resulting executable program survives.
	for _, name := range []string{
		"three", "few", "sparse3", "sparsefew", "bytes3", "go3", "short3",
		"prefix3", "parents3", "sweeps3", "small3", "shortfew", "smallfew",
		"bytesmall", "bytesfew", "fastfew", "prune3", "tight3", "tightfew", "bytetight",
	} {
		specs = append(specs, seriesPlan{name: name, estimate: 2 << 20, build: func() method4.Plan {
			opts := indexpanel.StateOptions{
				Sparse:   name != "three" && name != "few",
				ByteRows: strings.HasPrefix(name, "byte") || name == "fastfew",
			}
			if strings.HasSuffix(name, "few") {
				opts.MaxTables = 8
			}
			t, err := indexpanel.PackStates(p.a, m, k, opts)
			if err != nil {
				panic(err)
			}
			switch name {
			case "go3":
				return must(t.PlainCommands())
			case "short3", "shortfew":
				return must(t.Shorten())
			case "prefix3":
				return must(t.Reparent(indexpanel.StatePrefix))
			case "parents3":
				return must(t.Reparent(indexpanel.StateParents))
			case "sweeps3":
				return must(t.Reparent(indexpanel.StateSweeps))
			case "small3", "smallfew", "bytesmall":
				return must(t.Reparent(indexpanel.StateCheapest))
			case "prune3":
				return must(t.Reparent(indexpanel.StatePrune))
			case "tight3", "tightfew", "bytetight":
				return must(t.Reparent(indexpanel.StateTight))
			case "fastfew":
				return must(t.WideBytes())
			default:
				return t
			}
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
