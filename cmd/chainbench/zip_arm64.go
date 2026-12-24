//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/single"
	"fmatrix/panel"
)

func zipMethods(p *problem, dst []int32) []trial {
	if p.n != 4 || p.count != 1 {
		panic("zip requires a single four-column panel")
	}
	out := []trial{
		integer(p, false, dst, "dense", panel.Dense),
		integer(p, false, dst, "csr", panel.CSR),
		integer(p, false, dst, "local-chain", panel.LocalChain),
		integer(p, false, dst, "local-cover", panel.LocalCover),
	}
	record := func(name string, left, work int, run func() error) {
		f := func() {
			if err := run(); err != nil {
				panic(err)
			}
		}
		check := func() {
			for j, v := range p.want {
				dst[j] = ^v
			}
			f()
			verify(p, dst, 0, name)
		}
		out = append(out, trial{method: single.Method{Name: name, Run: f}, check: check, left: left, work: int64(work)})
	}
	x, err := blockdot.PackCSR3(p.a, p.m, p.k)
	if err != nil {
		panic(err)
	}
	record("csr3", x.Bytes(), 0, func() error { return x.Mul4(dst, p.b) })
	for _, name := range []string{"zip-words", "zip-four", "zip-eight"} {
		q, err := blockdot.PackZip4(p.a, p.m, p.k, name)
		if err != nil {
			panic(err)
		}
		w := make([]uint32, q.WorkLen4())
		record(name, q.Bytes(), len(w)*4, func() error { return q.Mul4(dst, p.b, w) })
	}
	return out
}
