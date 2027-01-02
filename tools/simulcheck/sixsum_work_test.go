//go:build goexperiment.simd

package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"fmatrix/internal/single"
)

func TestSixsumStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_SIXSUM") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	fmt.Println("sixsum-work,case,seed,m,k,n,right,method,rows,width,macs,checks,b,c,gram_pairs,alerts,bad_main,bad_check,top_tests,passed_top,selective,full,dots,fallback")
	probed := map[[3]int]bool{}
	for _, c := range sixsumCases() {
		r := drawRows(c)
		w := r.tripleWork()
		g := r.sixSuite(w)
		for j := range r.b {
			m, k, n := r.m, r.k, r.n
			reset := func() {
				for i := range w.dst {
					w.dst[i] = 9999
				}
			}
			emit := func(name string, width, q, b, high, pairs int, s sixStats, fallback bool) {
				checkPartOutput(t, r, w, j, name)
				if fallback {
					width, q = n/2, 0
				} else {
					key := [3]int{m, k, width}
					if !probed[key] {
						checkScaledKernel(t, m, k, width)
						probed[key] = true
					}
				}
				fmt.Printf("sixsum-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t\n",
					c.name, c.seed, m, k, n, j, name, m, width, int64(m)*int64(k)*int64(width), q, b, high, pairs,
					s.alerts, s.badMain, s.badCheck, s.topTests, s.passedTop, s.selective, s.full, s.dots, fallback)
			}
			b := g.scaled[j]
			x := checkScaledAnswer(t, r, w, b, j, scaledTop, g.cols[j])
			emit("scaled", b.width, b.q, b.rule.b, b.rule.c, 0, sixStats{alerts: x.alerts, badMain: x.badMain, badCheck: x.badCheck, selective: x.repaired, full: x.alerts - x.repaired, dots: x.dots}, x.fallback)
			for i, p := range []*sidonPlan{g.coarse[j], g.full[j]} {
				reset()
				y := p.run(w, j, false)
				emit([]string{"sidon", "cubic"}[i], p.width, p.q, sidonB, sidonC, p.q*p.span*(2*p.span-1),
					sixStats{alerts: y.alerts, badMain: y.badMain, badCheck: y.badCheck, selective: y.recovered, full: y.alerts - y.recovered, dots: y.dots}, false)
			}
			var old, combined sixStats
			for _, v := range []struct {
				name        string
				p           *sixPlan
				energy, top bool
			}{
				{"sixsum", g.adaptive[j], true, true}, {"maxsix", g.adaptive[j], false, true},
				{"base408", g.old[j], false, true}, {"fixed460", g.wide[j], true, true},
				{"eachsix", g.old[j], false, false}, {"binary", g.binary[j], false, false},
			} {
				reset()
				p := v.p
				s := p.run(w, j, v.energy, v.top)
				if s.alerts != s.selective+s.passedTop+s.full {
					t.Fatal(v.name, s)
				}
				if v.name == "base408" {
					old = s
				}
				if v.name == "eachsix" && (s.dots < old.dots || s.alerts != old.alerts) {
					t.Fatal("top check", s, old)
				}
				if v.name == "sixsum" {
					combined = s
				}
				if v.name == "maxsix" && s.dots != combined.dots {
					t.Fatal("screen disagreement", s, combined)
				}
				pairs := 0
				if p.rule.span == sixSpan {
					pairs = p.q * sixSpan * (2*sixSpan - 1)
				}
				emit(v.name, p.width, p.q, p.rule.b, p.rule.c, pairs, s, false)
			}
		}
		runtime.GC()
	}
}
