//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/depthplan"
	"fmatrix/internal/single"
	"fmt"
	"os"
	"runtime"
	"testing"
)

func TestTurnStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_TURN") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	fmt.Println("turn-work,case,seed,m,k,n,right,method,rows,cols,macs,calls,bands,adds,peak_depth,left_words,right_words,peak_live_words,external_words,input_bytes,extra_bit,column_bound,g,retried_outputs,moved_words")
	fmt.Println("turn-cuts,m,k,n,method,call,band,first_row,rows,at,depth,lo,hi,old,offset,keep,expanded_words,moved_words,live_words")
	probes := map[[3]int]bool{}
	probe := func(m, k, n int) {
		key := [3]int{m, k, n}
		if !probes[key] {
			if k < 2 {
				t.Fatal("probe depth", key)
			}
			checkScaledKernel(t, m, k, n)
			checkWaveAddition(t, m, k, n)
			probes[key] = true
		}
	}

	for i, c := range turnCases() {
		r := drawReProduct(c)
		g := r.leanSuite()
		p := g.plan
		m, k, n, l := r.m, r.k, r.n, g.l
		orders := turnOrders(m, k, n)
		if i < 4 {
			// Include the controls with the same scaled arithmetic.
			for _, z := range []struct {
				parts []depthplan.Band
				w     int
			}{{p.best, n}, {g.orders[0].parts, l}} {
				for _, b := range turnBalanced(k, z.parts) {
					for _, d := range b.Depths {
						probe(b.Rows, d, z.w)
					}
				}
			}
			for rem := m; rem > 0; {
				rows := g.residentRows(rem)
				probe(rows, k, l)
				rem -= rows
			}
			limit, balance := g.capacity(wavesBalanced)
			for at := 0; at < k; {
				d := waveChunk(k-at, limit, balance)
				probe(m, d, l)
				at += d
			}
			for _, v := range orders {
				band := -1
				for ix, a := range v.calls {
					if !a.add {
						band++
					}
					live := (m-a.begin+a.hi-a.lo)*l + a.d*a.rows
					if live > m*n {
						t.Fatal("peak", c, v.name, a)
					}
					copyWords := 0
					if a.old != a.offset {
						copyWords = a.keep * l
					}
					fmt.Printf("turn-cuts,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
						m, k, n, v.name, ix, band, a.begin, a.rows, a.at, a.d, a.lo, a.hi, a.old, a.offset, a.keep, (a.hi-a.lo-a.keep)*l, copyWords, live)
					probe(a.rows, a.d, l)
				}
				if v.name == "turn" && (v.reads != k || v.moves != 0) {
					t.Fatal("once", c, v)
				}
			}
		}
		for j := range r.b {
			moved := 0
			reset := func() {
				for i := range g.w.dst {
					g.w.dst[i] = 98765
				}
			}
			emit := func(name string, rows, cols, size, redo int, s leanStats) {
				checkPartOutput(t, r, g.w, j, name)
				if s.calls < 1 || s.calls <= s.adds || s.left != rows*k || s.right < cols*k || s.live > m*n || s.live < rows*cols || redo < 0 || redo > m*n {
					t.Fatal(c.name, j, name, s)
				}
				fmt.Printf("turn-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%d,%d,%d,%d\n",
					c.name, c.seed, m, k, n, j, name, rows, cols, int64(rows)*int64(cols)*int64(k), s.calls, s.calls-s.adds, s.adds, s.peak, s.left, s.right, s.live, s.external, size, name == "bit", s.bound, s.g, redo, moved)
			}

			g.controlWork(t, j, reset, emit)
			reset()
			a := p.modes()[0]
			u := p.runLean(g.w.dst, nil, j, a)
			leanCheckWork(t, p, a, u)
			emit("lean", p.t, n, len(p.left)+len(p.right[j]), 5*u.groups, u)
			for _, v := range orders {
				reset()
				z := g.runTurn(g.w.dst, j, v)
				if z.right != v.reads*l || z.calls != len(v.calls) || z.bands != v.bands {
					t.Fatal(c, v.name, z)
				}
				moved = v.moves * l
				emit(v.name, m, l, len(g.left)+len(g.right[j]), 5*z.groups, leanStats{calls: z.calls, adds: z.adds, peak: z.peak, left: z.left, right: z.right, live: z.peakWords, g: g.rule.v.g})
			}
		}
		runtime.GC()
	}
}
