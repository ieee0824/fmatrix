//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/single"
	"fmatrix/panel"
)

// Confirm the earlier serial timing in the same process as the new
// implementation. Both paths build their right table on every product.
func confirmation(p *problem, dst []int32) []trial {
	if p.n != 4 || p.count != 1 {
		panic("confirm requires one four-column product")
	}
	out := []trial{
		integer(p, false, dst, "dense", panel.Dense),
		integer(p, false, dst, "csr", panel.CSR),
		integer(p, false, dst, "local-two", panel.LocalTwo),
		integer(p, false, dst, "local-chain", panel.LocalChain),
		integer(p, false, dst, "local-cover", panel.LocalCover),
	}
	for _, name := range []string{"serial-two", "serial-chain", "cover-generic"} {
		var q *blockdot.Patch4
		var err error
		switch name {
		case "serial-two":
			q, err = blockdot.PackTwo4(p.a, p.m, p.k, false, false)
		case "serial-chain":
			q, err = blockdot.PackChain4(p.a, p.m, p.k, false, false)
		case "cover-generic":
			q, err = blockdot.PackCover4(p.a, p.m, p.k)
		}
		if err != nil {
			panic(err)
		}
		w := make([]uint32, q.WorkLen4())
		if err = q.Right4(p.b, w); err != nil {
			panic(err)
		}
		var mul func()
		if name == "cover-generic" {
			mul = func() {
				if err := q.Mul4(dst, w); err != nil {
					panic(err)
				}
			}
		} else {
			kernels, _, err := q.BenchSchedules4(dst, w)
			if err != nil {
				panic(err)
			}
			mul = kernels["serial"]
		}
		f := func() {
			if err := q.Right4(p.b, w); err != nil {
				panic(err)
			}
			mul()
		}
		check := func() {
			for j, v := range p.want {
				dst[j] = ^v
			}
			f()
			verify(p, dst, 0, name)
		}
		out = append(out, trial{method: single.Method{Name: name, Run: f}, check: check, left: q.Bytes(), work: int64(4 * len(w))})
	}
	return out
}
