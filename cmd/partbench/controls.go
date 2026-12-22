//go:build benchcontrol

package main

import (
	"fmatrix/blockquant"
	"fmatrix/lowbit"
	"strconv"
	"strings"
)

type allFull struct{ *lowbit.SegmentedLeft }

func (p allFull) MulVec(dst []float32, x []int8) error { return p.MulFull(dst, x) }

func init() {
	original = func(p *lowbit.SegmentedLeft) operator { return allFull{p} }
	separateSort = blockquant.SeparateSort
	conventional = func(p *problem, q *blockquant.Plan, g int) operator {
		l := must(lowbit.PackLeft(q.Digits, p.m, p.k, 4))
		c := must(l.Conventional())
		return must(must(c.WithScales(min(g, p.k), p.scales(q, g))).Quad())
	}
	controls = func(p *trial, name string) bool {
		// e.g. match32-low64 uses the shifted lower digit only up
		// to length 64. All versions read identical signed pairs.
		if base, n, ok := strings.Cut(name, "-low"); ok {
			v := p.values[base]
			limit := must(strconv.Atoi(n))
			if v == nil {
				panic("unknown base plan " + base)
			}
			s := must(v.plan.Pack())
			p.add(name, v, s.Bytes(), func(dst []float32, x []int8) error {
				return s.MulShort(dst, x, limit)
			})
			return true
		}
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
