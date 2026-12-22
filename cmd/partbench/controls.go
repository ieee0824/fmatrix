//go:build benchcontrol

package main

import "fmatrix/lowbit"

func init() {
	controls = func(p *trial, name string) bool {
		switch name {
		case "explicit":
			v := p.values["fit"]
			s := must(v.plan.Pack()).Explicit()
			p.add(name, v, s.Bytes(), s.MulVec)
		case "std32", "std512":
			v := p.values["peak"+name[3:]]
			g := 512
			if name == "std32" {
				g = 32
			}
			l := must(lowbit.PackLeft(v.plan.Digits, p.m, p.k, 4))
			c := must(l.Conventional())
			s := must(must(c.WithScales(min(g, p.k), p.scales(v.plan, g))).Quad())
			p.add(name, v, s.Bytes(), s.MulVec)
		default:
			return false
		}
		return true
	}
}
