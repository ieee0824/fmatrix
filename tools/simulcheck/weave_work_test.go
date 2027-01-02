//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"fmt"
	"os"
	"runtime"
	"testing"
)

// The prepared "scaled" control has no byte stream. Its transformed
// FP32 payload is shown separately, excluding support masks. The small
// arrays for one output row and library-internal buffers are not panels.
func TestWeaveStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_WEAVE") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	fmt.Println("weave-work,case,seed,m,k,n,right,method,width,macs,calls,peak_depth,panel_bytes,external_panel_bytes,input_bytes,prepared_fp32_bytes,projection_table_bytes,adds_per_group,depth_one,b,c,spacing,guard_bit,blind,alerts,bad_main,bad_check,retried_lanes,retried_outputs")
	probed := map[[3]int]bool{}
	for _, c := range weaveCases() {
		r := drawReProduct(c)
		g := r.weSuite()
		m, k, n := r.m, r.k, r.n
		for j := range r.b {
			reset := func() {
				for i := range g.w.dst {
					g.w.dst[i] = 98765
				}
			}
			emit := func(name string, width, calls, peak int, external bool, right, table, adds int, one, bit, blind bool, v scaledRule, s weRetry, dots int) {
				checkPartOutput(t, r, g.w, j, name)
				if calls < 1 || peak < 1 || calls*peak < k || dots < 0 || dots > m*n {
					t.Fatal(c.name, name)
				}
				panel := 4 * (m + width) * peak
				stored, prepared, extra := len(g.left)+right, 0, 0
				if name == "scaled" {
					stored, prepared, panel = 0, 4*(m+width)*k, 0
				} else if external {
					extra = panel
				} else if panel+4*m*width > 4*m*n {
					t.Fatal("space", name)
				}
				fmt.Printf("weave-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%d,%d,%d,%t,%t,%d,%d,%d,%d,%d\n",
					c.name, c.seed, m, k, n, j, name, width, int64(m)*int64(k)*int64(width), calls, peak, panel, extra,
					stored, prepared, table, adds, one, v.b, v.c, v.weights[3], bit, blind, s.alerts, s.main, s.check, s.lanes, dots)
			}
			var rule scaledRule
			reset()
			g.ordinary(j, false)
			emit("plain5", n, 1, k, true, len(g.plain[j]), 0, 0, false, false, false, rule, weRetry{}, 0)
			reset()
			g.ordinary(j, true)
			emit("cols5", n/2, 1, k, true, len(g.cols[j]), 0, 0, false, false, false, rule, weRetry{}, 0)
			reset()
			pair := g.paired(j)
			emit("pair5", n/2, pair.calls, pair.peak, false, len(g.cols[j]), 0, 0, false, false, false, rule, weRetry{}, 2*pair.repairs)
			reset()
			w := g.waves.runWaves(g.w.dst, nil, j, wavesBalanced)
			emit("waves", 2*n/5, w.calls, w.peak, false, len(g.waves.right[j]), 0, 0, false, false, false, rule, weRetry{}, 5*w.groups)
			var baseline weStats
			for _, v := range weVariants() {
				reset()
				s := g.apply(j, v)
				if v.kind == wePlanes {
					baseline = s
				}
				if !v.single && v.policy != weBlind && s != baseline {
					t.Fatal(c.name, j, v.name, s, baseline)
				}
				adds := [5]int{7, 7, 9, 8, 23}[v.kind]
				one := v.kind == weFlat || v.kind == weFlat8
				emit(v.name, g.width, s.calls, s.peak, v.single, len(g.right[v.kind][j]), 4*v.kind.tableWords(), adds, one, v.policy == weCached, s.blind, g.check.rule, s.weRetry, 3*s.redo)
				for at := 0; at < k; {
					d := waveChunk(k-at, s.peak, true)
					key := [3]int{m, d, g.width}
					if !probed[key] {
						checkScaledKernel(t, m, d, g.width)
						checkWaveAddition(t, m, d, g.width)
						probed[key] = true
					}
					at += d
				}
			}
			reset()
			a := g.prepared(j)
			if a.fallback {
				t.Fatal("prepared control switched to pairs")
			}
			z := weRetry{alerts: a.alerts, main: a.badMain, check: a.badCheck, lanes: a.alerts - a.repaired}
			emit("scaled", g.warm[j].width, 1, k, false, 0, 0, 0, false, false, false, g.warm[j].rule, z, a.dots)
		}
		runtime.GC()
	}
}
