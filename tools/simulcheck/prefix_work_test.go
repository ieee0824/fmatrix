//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"fmt"
	"os"
	"runtime"
	"testing"
)

func TestPrefixPanels(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("requires Accelerate")
	}
	defer single.Start()()
	for _, k := range []int{1, 8192, 8193, 14321, 24610, 32768} {
		r := drawTritProduct(rectCase{"controls", 3, k, 30, 27531}, prefixMax)
		for i := range k {
			r.a[i] = 1
		}
		for j := range r.b[0] {
			r.b[0][j] = -1
		}
		r.reference()
		w := r.partWork()
		pairs := r.pairsWithin(w, prefixMax)
		g := r.prefixPanels(w.dst)
		for j := range r.b {
			for _, screen := range []bool{false, true} {
				pairs.run(w, j, screen)
				checkPartOutput(t, r, w, j, "pairs")
			}
			for _, mode := range []normMode{normEach, normRecoded} {
				runPrefixPanels(g, j, mode)
				checkPartOutput(t, r, w, j, "norm panels")
			}
		}
	}
}

func TestPrefixStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_PREFIX") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	fmt.Println("prefix-work,case,seed,m,k,n,right,method,calls,peak,macs,extra_macs,packed_scalars,backup_bytes,raw_external,raw_output,alerts,bad,recovered,repairs")
	fmt.Println("prefix-cuts,case,method,begin,end,support,previous_half,half,limit")
	probed := map[[4]int]bool{}
	for _, tc := range prefixCases() {
		r := drawTritProduct(tc, prefixMax)
		w := r.partWork()
		p := r.prefixVariants()
		g := r.prefixPanels(w.dst)
		pairs := r.pairsWithin(w, prefixMax)
		m, k, n, h := r.m, r.k, r.n, r.n/5
		probe := func(d, lda int) {
			key := [4]int{m, d, 2 * h, lda}
			if !probed[key] {
				checkPartKernel(t, m, d, 2*h, lda)
				probed[key] = true
			}
		}
		for _, v := range p {
			var old prefixRule
			for _, d := range v.plan.steps {
				probe(d.end-d.begin, k)
				fmt.Printf("prefix-cuts,%s,%s,%d,%d,%d,%d,%d,%d\n", tc.name, v.name, d.begin, d.end, d.peak, old.half, d.rule.half, d.rule.limit(old))
				old = d.rule
			}
		}
		for _, v := range g {
			for _, d := range v.source.parts {
				probe(d.end-d.begin, v.source.k)
			}
		}
		for j := range r.b {
			emit := func(name string, calls, peak, width, backup, ext, inside int, st normStats) {
				checkPartOutput(t, r, w, j, name)
				fmt.Printf("prefix-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", tc.name, tc.seed, m, k, n, j, name, calls, peak, int64(m)*int64(k)*int64(width), st.extra, k*width, backup, ext, inside, st.alerts, st.bad, st.recovered, st.repairs)
			}
			for i, name := range []string{"pair", "screen"} {
				s := pairs.run(w, j, i == 1)
				if s.fallback {
					t.Fatal("unexpected fallback", tc.name, j, name)
				}
				a := pairs.simple
				if i == 1 {
					a = pairs.screen
				}
				peak := 0
				for _, d := range a {
					peak = max(peak, d.peak)
				}
				emit(name, s.sections, peak, n/2, 0, len(pairs.raw), 0, normStats{})
			}
			for i, name := range []string{"norms", "each"} {
				st := runPrefixPanels(g, j, []normMode{normRecoded, normEach}[i])
				ext := len(g[0].source.raw)
				if len(g) > 1 {
					ext += m * n
				}
				count, peak := 0, 0
				for _, v := range g {
					count += len(v.source.parts)
					for _, d := range v.source.parts {
						peak = max(peak, d.peak)
					}
				}
				emit(name, count, peak, 2*h, k*h, ext, 0, st)
			}
			for _, v := range p {
				for i := range w.dst {
					w.dst[i] = 9999
				}
				a := v.plan
				repairs := a.run(w, j)
				peak, inside := 0, 4*m*h
				if a.stack != nil {
					inside = 2 * m * h
				}
				for _, d := range a.steps {
					peak = max(peak, d.peak)
				}
				emit(v.name, len(a.steps), peak, 2*h, k*h, len(a.stack), inside, normStats{alerts: repairs, repairs: repairs, extra: int64(repairs) * int64(k)})
			}
		}
		runtime.GC()
	}
}
