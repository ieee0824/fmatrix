//go:build goexperiment.simd

package main

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"

	"fmatrix/internal/single"
)

func TestSidonStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_SIDON") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	fmt.Println("sidon-work,case,seed,m,k,n,right,method,rows,width,macs,checks,distance,gram_pairs,gram_words,gram_min,gram_max,alerts,bad_main,bad_check,recovered,dots,fallback")
	probed := map[[3]int]bool{}
	for _, c := range sidonCases() {
		r := drawRows(c)
		w := r.tripleWork()
		g := r.sidonSuite(w)
		for j := range r.b {
			m, k, n := r.m, r.k, r.n
			emit := func(name string, rows, width, checks int, p *sidonPlan, s sidonStats, fallback bool) {
				checkPartOutput(t, r, w, j, name)
				if !fallback {
					key := [3]int{rows, k, width}
					if !probed[key] {
						checkScaledKernel(t, rows, k, width)
						probed[key] = true
					}
				} else {
					rows, width = m, n/2
					checks = 0
				}
				pairs, d, lo, hi := 0, 0, 0, 0
				if p != nil {
					pairs = p.q * p.span * (2*p.span - 1)
					d = p.code.distance
					lo, hi = slices.Min(p.gram), slices.Max(p.gram)
				}
				fmt.Printf("sidon-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t\n", c.name, c.seed, m, k, n, j, name, rows, width, int64(rows)*int64(k)*int64(width), checks, d, pairs, pairs*g.masks.words, lo, hi, s.alerts, s.badMain, s.badCheck, s.recovered, s.dots, fallback)
			}
			b := g.scaled[j]
			x := checkScaledAnswer(t, r, w, b, j, scaledTop, g.cols[j])
			emit("scaled", m, b.width, b.q, nil, sidonStats{x.alerts, x.badMain, x.badCheck, x.repaired, x.dots}, x.fallback)
			y := checkAdjacentAnswer(t, r, w, g.adjacent, j, adjacentBoth, g.cols[j])
			emit("adjacent", m/2, 3*n/4, 0, nil, sidonStats{alerts: y.alerts, badMain: y.bad, dots: y.dots}, y.fallback)
			for i, name := range []string{"sidon", "cubic", "whole"} {
				p := g.sidon[j]
				if i == 1 {
					p = g.cubic[j]
				}
				for u := range w.dst {
					w.dst[u] = 9999
				}
				s := p.run(w, j, i == 2)
				emit(name, m, p.width, p.q, p, s, false)
			}
			for u := range w.dst {
				w.dst[u] = 9999
			}
			e := g.eleven[j]
			z := e.run(w, j)
			emit("eleven", m, 4*e.h, 0, nil, z, false)
		}
		runtime.GC()
	}
}
