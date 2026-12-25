//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/single"
)

func octetMethods(p *problem, dst []int32, study string) []trial {
	if p.n != 4 || p.count != 1 {
		panic("one 4-column panel required")
	}
	var out []trial
	names := [...]string{"words-4", "words-8", "index-16", "index-12", "frame-4", "frame-8", "split-12", "base-8"}
	order := [...]int{blockdot.Words4, blockdot.Words8, blockdot.Index16, blockdot.Index12}
	if study == "base8" {
		order = [...]int{blockdot.Index12, blockdot.FrameEight, blockdot.Split12, blockdot.Base8}
	} else if study == "frames" {
		order = [...]int{blockdot.Words8, blockdot.Index12, blockdot.FrameFour, blockdot.FrameEight}
	}
	for _, mode := range order {
		name := names[mode]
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
