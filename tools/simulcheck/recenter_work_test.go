//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"fmt"
	"os"
	"runtime"
	"testing"
)

// Record panel counts and the number of output entries rejected by
// the fast path. An output that was recovered inside an integer
// five-answer operation is counted once, just like an ordinary dot.
func TestRecenterStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_RECENTER") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	fmt.Println("recenter-work,case,seed,m,k,n,right,method,rows,width,macs,sections,calls,adds,peak_depth,panel_bytes,external_panel_bytes,tag_bytes,input_bytes,repairs,retried_outputs")
	probed := map[[3]int]bool{}
	for _, c := range recenterCases() {
		r := drawReProduct(c)
		g := r.reSuite()
		w := rowWork{dst: g.dst}
		m, k, n := r.m, r.k, r.n
		for j, b := range r.b {
			// A separate scalar path checks both boundary and interior dots
			// against the full population-count oracle on the same input.
			for i := range 64 {
				row, col := (i*911)%m, (i*137)%n
				if i == 63 {
					row, col = m-1, n-1
				}
				var v int32
				for l := range k {
					v += int32(r.a[row*k+l]) * int32(b[l*n+col])
				}
				if v != r.want[j][row*n+col] {
					t.Fatal(c, j, row, col)
				}
			}
			reset := func() {
				for i := range g.dst {
					g.dst[i] = 99999
				}
			}
			emit := func(name string, width, outputs, tagBytes, readBytes int, external bool, st reStats) {
				checkPartOutput(t, r, &w, j, name)
				off := 0
				panel := 4 * (m + width) * st.peak
				if external {
					off = panel
				}
				if st.calls < st.steps || st.calls <= st.adds || st.repairs*outputs > m*n {
					t.Fatal(name, st)
				}
				if !external && panel+tagBytes+4*m*width > 4*m*n {
					t.Fatal("space", name, st)
				}
				fmt.Printf("recenter-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					c.name, c.seed, m, k, n, j, name, m, width, int64(m)*int64(k)*int64(width), st.steps, st.calls, st.adds, st.peak, panel, off, tagBytes, len(g.left)+readBytes, st.repairs, st.repairs*outputs)
			}
			reset()
			emit("plain5", n, 1, 0, len(g.plain[j]), true, g.plainProduct(j))
			reset()
			emit("pair5", n/2, 2, 0, len(g.pairs[j]), false, g.pairProduct(j))
			fixed := -1
			for _, v := range reVariants() {
				reset()
				external := v.mode.outside()
				var work []float32
				if external {
					work = g.work
				}
				s := g.run(g.dst, work, j, v.mode)
				tags := m * g.slots * 4
				if v.mode.reset() {
					tags = m * g.h * 8
				}
				if v.mode == reTight {
					tags = 4 * reTinyWords(m*g.h)
				}
				if v.mode == reReset {
					fixed = s.repairs
				}
				if v.mode != reMix && v.mode != reSupport && s.repairs != fixed {
					t.Log("different overflow paths", c.name, j, v.name, fixed, s.repairs)
				}
				emit(v.name, 2*g.h, 5, tags, len(g.right[j]), external, s)
				if j == 0 {
					for step := range s.steps {
						end := (step + 1) * k / s.steps
						for at := step * k / s.steps; at < end; {
							d := waveChunk(end-at, g.capacity(v.mode), true)
							key := [3]int{m, d, 2 * g.h}
							if !probed[key] {
								checkScaledKernel(t, m, d, 2*g.h)
								checkWaveAddition(t, m, d, 2*g.h)
								probed[key] = true
							}
							at += d
						}
					}
				}
			}
		}
		runtime.GC()
	}
}
