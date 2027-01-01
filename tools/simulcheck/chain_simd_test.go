//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
)

func checkChainAnswer(t *testing.T, r *rowData, w *rowWork, p *chainRows, j int) chainStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = -8888
	}
	st := p.run(r, w, j)
	for i, want := range r.want[j] {
		if w.dst[i] != float32(want) {
			t.Fatalf("right=%d index=%d got=%g want=%d", j, i, w.dst[i], want)
		}
	}
	if st.columns > st.changed || st.inner > st.changed || st.dots > 2*p.h*r.n {
		t.Fatal(st)
	}
	return st
}

// Check the rounding counterexample with vector-sized inputs even
// without Accelerate. The low and middle digits must both be centered.
func TestChainSplit(t *testing.T) {
	for _, b := range []int{121, 127} {
		const n = 1027
		src := make([]float32, n)
		dst := make([]float32, n*3)
		for i := range src {
			src[i] = float32([]int{-11925095, 10402431, 11939615, 123, -257, 0, 1024 * (b*b + b + 1)}[i%7])
			if i%2 == 0 {
				src[i] = -src[i]
			}
		}
		chainSplit(dst, src, 0, b, n, n)
		for i, x := range src {
			v := int(x)
			a := centeredOdd(v, b)
			q := (v - a) / b
			c := centeredOdd(q, b)
			if dst[i] != float32(a) || dst[n+i] != float32(c) || dst[n*2+i] != float32((q-c)/b) {
				t.Fatal(b, i, v)
			}
		}
	}
}

func TestChainProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range [][4]int{{0, 1, 7, 1}, {0, 1024, 137, 2}, {1, 1024, 5, 1}, {3, 1024, 129, 1}, {4, 1024, 4, 1}, {5, 1024, 3, 1}, {6, 1024, 31, 1}} {
		r := chainFixture(c[0], c[1], c[2], c[3])
		w, p, f := r.tripleWork(), r.chainPlan(), r.independentChecks()
		for j := range r.b {
			st := checkChainAnswer(t, r, w, p, j)
			if j == 0 {
				want := chainReference(t, r, j)
				if st != want {
					t.Fatal(c, j, st, want)
				}
			}
			checkCarryAnswer(t, r, w, f, j)
		}
	}
}

func TestChainStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_CHAIN") != "1" {
		t.Skip("opt-in full study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("chain-work,case,seed,m,k,n,right,checks,fixed_checks,spare_checks,macs,outer_macs,fixed_macs,spare_macs,pair_macs,columns,outer,inner,changed,dots,fixed_changed,fixed_dots,spare_changed,spare_dots")
	for _, c := range chainCases() {
		r := drawRows(c)
		w, p, f, spare := r.tripleWork(), r.chainPlan(), r.independentChecks(), r.carryRows()
		spare.widen(r)
		h := p.h
		checks := h / chainTile * chainChecks
		macs := func(checks int) int64 { return int64(h+checks) * int64(r.k) * int64(r.n) }
		for j := range r.b {
			st := checkChainAnswer(t, r, w, p, j)
			fs := checkCarryAnswer(t, r, w, f, j)
			ss := checkCarryAnswer(t, r, w, spare, j)
			fmt.Printf("chain-work,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
				c.name, c.seed, r.m, r.k, r.n, j, checks, len(f.packets), len(spare.packets), macs(checks), checks*chainExtra*r.n, macs(len(f.packets)), macs(len(spare.packets)), macs(r.m/2-h),
				st.columns, st.outer, st.inner, st.changed, st.dots, fs.changed, fs.dots, ss.changed, ss.dots)
		}
		runtime.GC()
	}
}
