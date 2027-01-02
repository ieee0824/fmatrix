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

// Keep both orientations and all eight product controls on matching
// operands and the same output address in both workload checks.
func (g *leanSuite) controlWork(t *testing.T, j int, reset func(), emit func(string, int, int, int, int, leanStats)) {
	t.Helper()
	p := g.plan
	m, k, n, l := g.m, g.k, g.n, g.l
	reset()
	g.ordinary(j)
	common := leanStats{calls: 1, peak: k, left: m * k, right: n * k, live: m * n, external: (m + n) * k}
	emit("plain5", m, n, len(g.left)+len(g.plain[j]), 0, common)
	reset()
	if g.colsProduct(j) {
		t.Fatal("unexpected full fallback")
	}
	common.right = n * k / 2
	emit("cols5", m, n/2, len(g.left)+len(g.cols[j]), 0, common)
	reset()
	a := g.paired(j)
	emit("pair5", m, n/2, len(g.left)+len(g.cols[j]), 2*a.repairs, leanStats{calls: a.calls, adds: a.adds, peak: a.peak, left: m * k, right: k * n / 2, live: m*n/2 + (m+n/2)*a.peak})
	reset()
	q := g.runWaves(g.w.dst, nil, j, wavesBalanced)
	size := len(g.left) + len(g.right[j])
	emit("waves", m, l, size, 5*q.groups, leanStats{calls: q.calls, adds: q.calls - 1, peak: q.peak, left: m * k, right: l * k, live: m*l + (m+l)*q.peak, g: g.rule.v.g})
	reset()
	z := g.runWaves(g.w.dst, nil, j, wavesResident)
	peak := 0
	for rem := m; rem > 0; {
		rows := g.residentRows(rem)
		rem -= rows
		peak = max(peak, (m-rem)*l+(rows+l)*k)
	}
	emit("resident", m, l, size, 5*z.groups, leanStats{calls: z.calls, peak: k, left: m * k, right: l * k, live: peak, g: g.rule.v.g})
	reset()
	u := g.apply(j, g.orders[0])
	emit("tall", m, l, size, 5*u.groups, leanStats{calls: u.calls, adds: u.adds, peak: u.peak, left: u.left, right: u.right, live: u.peakWords, g: g.rule.v.g})
	reset()
	v := p.rowPair(g.w.dst, g.rowBytes, j)
	emit("rowpair", m/2, n, len(g.rowBytes)+len(p.right[j]), 2*v.groups, v)
}

func TestLeanStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_LEAN") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	fmt.Println("lean-work,case,seed,m,k,n,right,method,rows,cols,macs,calls,bands,adds,peak_depth,left_words,right_words,peak_live_words,external_words,input_bytes,extra_bit,column_bound,g,retried_outputs")
	fmt.Println("lean-cuts,m,k,n,method,rows,band,height,calls,peak_depth,through,live_words,external_words,proven_minimum_calls")
	probes := map[[3]int]bool{}
	probe := func(m, k, n int) {
		key := [3]int{m, k, n}
		if !probes[key] {
			checkScaledKernel(t, m, k, n)
			checkWaveAddition(t, m, k, n)
			probes[key] = true
		}
	}
	for i, c := range leanCases() {
		r := drawReProduct(c)
		g := r.leanSuite()
		p := g.plan
		m, k, n, l := r.m, r.k, r.n, g.l
		if i < 4 {
			for _, side := range [][3]int{{p.t, n, depthplan.Calls(p.best)}, {m, l, depthplan.Calls(g.orders[0].parts)}} {
				sh := depthplan.Shape{Rows: side[0], Cols: side[1], Inner: k, Words: int64(m * n)}
				if !sh.Certified(side[2]) {
					t.Fatal("missing certificate", side)
				}
			}
			for _, v := range p.modes() {
				done := 0
				for i, a := range v.parts {
					done += a.Rows
					extra := (a.Rows + n) * a.Depth
					live := done * n
					if !v.external {
						live += extra
						extra = 0
					}
					if live > m*n {
						t.Fatal("capacity", c.name, v, a)
					}
					fmt.Printf("lean-cuts,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", m, k, n, v.name, p.t, i, a.Rows, a.Calls, a.Depth, done, live, extra, depthplan.Calls(p.best))
					for at, step := 0, 0; step < a.Calls; step++ {
						d := 1 + (k-at-1)/(a.Calls-step)
						probe(a.Rows, d, n)
						at += d
					}
				}
			}
		}
		for j := range r.b {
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
				fmt.Printf("lean-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%d,%d,%d\n",
					c.name, c.seed, m, k, n, j, name, rows, cols, int64(rows)*int64(cols)*int64(k), s.calls, s.calls-s.adds, s.adds, s.peak, s.left, s.right, s.live, s.external, size, name == "bit", s.bound, s.g, redo)
			}
			g.controlWork(t, j, reset, emit)
			var mark, main leanStats
			for _, mode := range p.modes() {
				reset()
				var panel []float32
				if mode.external {
					panel = g.scratch
				}
				s := p.runLean(g.w.dst, panel, j, mode)
				leanCheckWork(t, p, mode, s)
				if mode.name == "lean" {
					main = s
				}
				if mode.policy == leanColumn && (len(p.column[j]) != len(p.right[j]) || s != main) {
					t.Fatal("column maximum", c.name, j, s, main)
				}
				if mode.policy == leanTree && (len(p.tree[j]) != len(p.right[j]) || s != main) {
					t.Fatal("embedded maximum", c.name, j, s, main)
				}
				if mode.policy == leanMark {
					if len(p.marked[j]) != len(p.right[j]) {
						t.Fatal("no prefix")
					}
					mark = s
				}
				if mode.policy == leanBit && s != mark {
					t.Fatal("guard disagreement")
				}
				emit(mode.name, p.t, n, len(p.left)+len(p.right[j]), 5*s.groups, s)
			}
		}
		runtime.GC()
	}
}
