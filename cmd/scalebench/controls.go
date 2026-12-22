//go:build benchcontrol

package main

import "fmatrix/lowbit"

func init() {
	referenceIndex = (*lowbit.IndexedLeft).ReferenceIndex
	controls = func(p *trial, l *lowbit.Left, s *lowbit.ScaledLeft) {
		for _, method := range []struct {
			name string
			mode int
		}{{"bquad2", 2}, {"bquad1", 1}, {"balanced32", 32}} {
			if !p.wants(method.name) {
				continue
			}
			b := must(s.Balance())
			if method.mode != 32 {
				b = must(b.Quad())
			}
			p.add(method.name, storage{left: b.Bytes(), right: int64(p.k)}, func(i int) error {
				return b.MulVariant(p.dst, p.vec(i), method.mode)
			}, nil)
		}
		for _, name := range []string{"scaled", "qscaled", "scaled32", "scvt"} {
			if !p.wants(name) {
				continue
			}
			a := must(l.Conventional())
			c := must(a.WithScales(p.g, p.scales))
			if name == "qscaled" {
				c = must(c.Quad())
			}
			if name == "scvt" {
				p.add(name, storage{left: c.Bytes(), right: int64(p.k)}, func(i int) error { return c.FixedConversion(p.dst, p.vec(i)) }, nil)
				continue
			}
			if name == "scaled32" {
				p.add(name, storage{left: c.Bytes(), right: int64(p.k)}, func(i int) error { return c.Mul32(p.dst, p.vec(i)) }, nil)
				continue
			}
			p.add(name, storage{left: c.Bytes(), right: int64(p.k)}, func(i int) error {
				return c.MulVec(p.dst, p.vec(i))
			}, nil)
		}
		if p.wants("split") {
			_, n := s.Workspace()
			sums := make([]int32, n)
			p.add("split", storage{left: s.Bytes(), right: int64(p.k), sums: n}, func(i int) error {
				return s.MulVecSplit(p.dst, p.vec(i), sums)
			}, nil)
		}
	}
}
