//go:build goexperiment.simd

package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"fmatrix/internal/depthplan"
	"fmatrix/internal/single"
)

// Each observation represents one exact product. Counts refer to the
// main SGEMMs. Retried output entries are reported separately. Resident
// keeps B inside the output. Retain has a separate copy of B.
func TestTallStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_TALL") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	fmt.Println("tall-work,case,seed,m,k,n,right,method,width,macs,calls,bands,adds,peak_depth,left_words,right_words,peak_live_words,external_words,input_bytes,retried_outputs")
	fmt.Println("tall-cuts,m,k,n,method,unit,band,rows,depth,calls,through,live_words,proven_minimum_calls")
	probed := map[[3]int]bool{}
	probe := func(rows, d, l int) {
		key := [3]int{rows, d, l}
		if !probed[key] {
			if d < 2 {
				t.Fatal("kernel probe needs d>=2")
			}
			checkScaledKernel(t, rows, d, l)
			checkWaveAddition(t, rows, d, l)
			probed[key] = true
		}
	}
	for i, c := range tallCases() {
		r := drawReProduct(c)
		g := r.tallSuite()
		m, k, n, l := r.m, r.k, r.n, g.l
		if len(g.orders) != 8 {
			t.Fatal("missing plans")
		}
		if i < 4 {
			shape := depthplan.Shape{Rows: m, Cols: l, Inner: k, Words: int64(m * n)}
			calls := depthplan.Calls(g.orders[0].parts)
			if !shape.Certified(calls) {
				t.Fatal("uncertified", c.name, calls)
			}
			for _, v := range g.orders {
				done := 0
				for ix, band := range v.parts {
					done += band.Rows
					peak := done*l + band.Rows*band.Depth
					if !v.retain {
						peak += l * band.Depth
					}
					if peak > m*n || band.Rows%v.unit != 0 {
						t.Fatal(c.name, v.name, band)
					}
					fmt.Printf("tall-cuts,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d\n",
						m, k, n, v.name, v.unit, ix, band.Rows, band.Depth, band.Calls, done, peak, calls)
					for step, at := 0, 0; step < band.Calls; step++ {
						d := v.unit * (1 + ((k-at)/v.unit-1)/(band.Calls-step))
						probe(band.Rows, d, l)
						at += d
					}
				}
			}
			for rem := m; rem > 0; {
				rows := g.residentRows(rem)
				probe(rows, k, l)
				rem -= rows
			}
			limit, balanced := g.capacity(wavesBalanced)
			for at := 0; at < k; {
				d := waveChunk(k-at, limit, balanced)
				probe(m, d, l)
				at += d
			}
		}
		for j := range r.b {
			reset := func() {
				for u := range g.w.dst {
					g.w.dst[u] = 98765
				}
			}
			emit := func(name string, width, right, redo int, s tallStats) {
				checkPartOutput(t, r, g.w, j, name)
				if s.calls < 1 || s.bands < 1 || s.bands+s.adds != s.calls || s.left != m*k || s.peakWords > m*n || s.peakWords < 1 || redo < 0 || redo > m*n {
					t.Fatal(c.name, name, j, s)
				}
				fmt.Printf("tall-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					c.name, c.seed, m, k, n, j, name, width, int64(m)*int64(k)*int64(width), s.calls, s.bands, s.adds, s.peak, s.left, s.right, s.peakWords, s.external, len(g.left)+right, redo)
			}
			reset()
			g.ordinary(j)
			base := tallStats{roomStats: roomStats{calls: 1, peak: k}, bands: 1, left: m * k, right: k * n, peakWords: m * n, external: (m + n) * k}
			emit("plain5", n, len(g.plain[j]), 0, base)
			reset()
			if g.colsProduct(j) {
				t.Fatal(c.name, j, "unexpected full fallback")
			}
			base.right = k * n / 2
			emit("cols5", n/2, len(g.cols[j]), 0, base)
			reset()
			a := g.paired(j)
			emit("pair5", n/2, len(g.cols[j]), 2*a.repairs, tallStats{
				roomStats: roomStats{calls: a.calls, peak: a.peak}, bands: 1, adds: a.adds, left: m * k, right: k * n / 2, peakWords: m*n/2 + (m+n/2)*a.peak})
			reset()
			q := g.runWaves(g.w.dst, nil, j, wavesBalanced)
			emit("waves", l, len(g.right[j]), 5*q.groups, tallStats{
				roomStats: q.roomStats, bands: 1, adds: q.calls - 1, left: m * k, right: k * l, peakWords: m*l + (m+l)*q.peak})
			reset()
			z := g.runWaves(g.w.dst, nil, j, wavesResident)
			peak := 0
			for rem := m; rem > 0; {
				rows := g.residentRows(rem)
				rem -= rows
				peak = max(peak, (m-rem)*l+(rows+l)*k)
			}
			emit("resident", l, len(g.right[j]), 5*z.groups, tallStats{
				roomStats: roomStats{calls: z.calls, peak: k}, bands: z.calls, left: m * k, right: k * l, peakWords: peak})
			for _, v := range g.orders {
				reset()
				s := g.apply(j, v)
				checkTallWork(t, g.wavesPlan, v, s)
				emit(v.name, l, len(g.right[j]), 5*s.groups, s)
			}
		}
		runtime.GC()
	}
}
