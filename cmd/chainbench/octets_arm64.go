//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/single"
)

func octetMethods(p *problem, dst []int32) []trial {
	if p.n != 4 || p.count != 1 {
		panic("one 4-column panel required")
	}
	var out []trial
	for mode, name := range []string{"words-4", "words-8", "index-16", "index-12"} {
		q, err := blockdot.PackOctets4(p.a, p.m, p.k, mode)
		if err != nil {
			panic(err)
		}
		w := make([]uint32, q.WorkLen4())
		run := func() {
			if err := q.Mul4(dst, p.b, w); err != nil {
				panic(err)
			}
		}
		check := func() {
			for j, v := range p.want {
				dst[j] = ^v
			}
			run()
			verify(p, dst, 0, name)
		}
		out = append(out, trial{method: single.Method{Name: name, Run: run}, check: check, left: q.Bytes(),
			work: int64(4 * len(w)), groups: q.Groups(), checksum: q.Checksum()})
	}
	return out
}
