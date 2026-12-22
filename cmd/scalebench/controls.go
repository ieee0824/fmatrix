//go:build benchcontrol

package main

import "fmatrix/lowbit"

func init() {
	controls = func(p *trial, l *lowbit.Left, s *lowbit.ScaledLeft) {
		for _, name := range []string{"scaled", "qscaled"} {
			if !p.wants(name) {
				continue
			}
			a := must(l.Conventional())
			c := must(a.WithScales(p.g, p.scales))
			if name == "qscaled" {
				c = must(c.Quad())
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
