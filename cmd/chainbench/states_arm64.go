//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
)

func stateTrials(p *problem, dst []int32, add func(string, method4.Plan, error), pack bool) []trial {
	m, k := p.m, p.k
	must := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	var specs []seriesPlan
	for _, name := range []string{"dense", "csr", "ones-or-csr", "direct8", "panel-byte", "panel-four"} {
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
	for _, spec := range []struct {
		name    string
		options indexpanel.StateOptions
	}{
		{"natural3", indexpanel.StateOptions{Natural: true}},
		{"three", indexpanel.StateOptions{}},
		{"few", indexpanel.StateOptions{MaxTables: 8}},
		{"naturalappend", indexpanel.StateOptions{Natural: true, Sparse: true}},
		{"sparse3", indexpanel.StateOptions{Sparse: true}},
		{"sparsefew", indexpanel.StateOptions{MaxTables: 8, Sparse: true}},
		{"bytes3", indexpanel.StateOptions{Sparse: true, ByteRows: true}},
		{"bytesfew", indexpanel.StateOptions{MaxTables: 8, Sparse: true, ByteRows: true}},
	} {
		specs = append(specs, seriesPlan{name: spec.name, estimate: 2 << 20, build: func() method4.Plan {
			return must(indexpanel.PackStates(p.a, m, k, spec.options))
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
