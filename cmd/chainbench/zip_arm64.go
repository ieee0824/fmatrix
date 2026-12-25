//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/single"
	"fmatrix/panel"
)

func zipMethods(p *problem, dst []int32, mode string) []trial {
	cells := mode == "cells"
	if p.n != 4 || p.count != 1 {
		panic("zip requires a single four-column panel")
	}
	out := []trial{integer(p, false, dst, "dense", panel.Dense)}
	if !cells {
		out = append(out, integer(p, false, dst, "csr", panel.CSR))
	}
	out = append(out, integer(p, false, dst, "local-chain", panel.LocalChain))
	if mode == "zip" {
		out = append(out, integer(p, false, dst, "local-cover", panel.LocalCover))
	}
	if mode == "pairs" {
		out = append(out, integer(p, false, dst, "local-pairs", panel.LocalPairs))
		for _, v := range []struct {
			name string
			kind panel.Format
		}{
			{"dense", panel.Dense}, {"csr", panel.CSR}, {"local-chain", panel.LocalChain}, {"local-pairs", panel.LocalPairs},
		} {
			out = append(out, integer(p, true, dst, "first-"+v.name, v.kind))
		}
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
	modes := []string{"zip-words", "zip-four", "zip-eight"}
	if cells {
		modes = append(modes, "zip-words8", "vote-one", "vote-16", "vote-4")
	}
	if mode == "pairs" {
		modes = []string{"zip-words8"}
	}
	for _, name := range modes {
		q, err := blockdot.PackZip4(p.a, p.m, p.k, name)
		if err != nil {
			panic(err)
		}
		w := make([]uint32, q.WorkLen4())
		record(name, q.Bytes(), len(w)*4, func() error { return q.Mul4(dst, p.b, w) })
		if cells {
			out[len(out)-1].groups = q.Groups()
			out[len(out)-1].codes = q.Choices
		}
	}
	return out
}
