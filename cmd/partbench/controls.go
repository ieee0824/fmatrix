//go:build benchcontrol

package main

import (
	"fmatrix/blockquant"
	"fmatrix/lowbit"
)

func init() {
	conventional = func(p *problem, q *blockquant.Plan, g int) operator {
		l := must(lowbit.PackLeft(q.Digits, p.m, p.k, 4))
		c := must(l.Conventional())
		return must(must(c.WithScales(min(g, p.k), p.scales(q, g))).Quad())
	}
	controls = func(p *trial, name string) bool {
		switch name {
		case "explicit":
			v := p.values["fit"]
			s := must(v.plan.Pack()).Explicit()
			p.add(name, v, s.Bytes(), s.MulVec)
		case "std32", "std512", "best32", "best512":
			g := 512
			if name == "std32" || name == "best32" {
				g = 32
			}
			var v *candidate
			if name[:3] == "std" {
				v = p.values["peak"+name[3:]]
			} else {
				v = p.values["fit"+name[4:]]
			}
			s := conventional(p.problem, v.plan, g)
			p.add(name, v, s.Bytes(), s.MulVec)
		default:
			return false
		}
		return true
	}
}
