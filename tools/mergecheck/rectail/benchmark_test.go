package main

import (
	"fmt"
	"runtime"
	"testing"
)

// Separate preparation (including the word circuit) from application.
// Full correctness checks live outside the timed loop.
func BenchmarkRectail(b *testing.B) {
	for _, shape := range [][2]int{{96, 0}, {96, 3}, {384, 0}} {
		c := config{n: shape[0], damage: shape[1], d: 3, seed: 43, rhs: 1, family: "scrambled"}
		a, err := sample(c)
		if err != nil {
			b.Fatal(err)
		}
		list := queries(a, c)
		b.Run(fmt.Sprintf("n%d/damage%d", c.n, c.damage), func(b *testing.B) {
			x := make([]uint64, a.cols)
			for j, v := range list[0].x {
				x[j] = uint64(v)
			}
			b.Run("apply/direct", func(b *testing.B) {
				y := make([]uint64, a.rows)
				b.ReportAllocs()
				for b.Loop() {
					denseWord(a, y, x)
				}
				runtime.KeepAlive(y)
				b.ReportMetric(float64(a.rows*(2*a.cols-1)), "arith/vector")
			})
			for _, method := range []string{"column", "pairs", "five", "all"} {
				p, _, err := prepare(a, c.d, c.damage, method)
				if err != nil {
					b.Fatal(err)
				}
				if _, err = verify(a, p, p.compile(false), p.compile(true), list, false); err != nil {
					b.Fatal(err)
				}
				for _, suffix := range []string{"", "-shared", "-inline"} {
					name := method + suffix
					build := func(p *plan) *circuit {
						v := p.compile(suffix != "")
						if suffix == "-inline" {
							return v.inlineSingles()
						}
						return v
					}
					b.Run("prepare/"+name, func(b *testing.B) {
						b.ReportAllocs()
						for b.Loop() {
							q, _, err := prepare(a, c.d, c.damage, method)
							if err != nil {
								b.Fatal(err)
							}
							runtime.KeepAlive(build(q))
						}
					})
					b.Run("apply/"+name, func(b *testing.B) {
						v := build(p)
						buf, y := make([]uint64, v.words()), make([]uint64, a.rows)
						copy(buf, x)
						b.ReportAllocs()
						for b.Loop() {
							v.apply(y, buf)
						}
						runtime.KeepAlive(y)
						b.ReportMetric(float64(v.ops.mul+v.ops.add), "arith/vector")
					})
				}
			}
		})
	}
}
