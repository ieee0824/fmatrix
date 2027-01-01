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

func TestOctetsVectors(t *testing.T) {
	const h = 240003
	src, dst, want := make([]float32, h*3), make([]float32, h*8), make([]float32, h*8)
	valid := make([]int32, h)
	pos := 0
	octetExamples(h, func(x [8]int) {
		for j, v := range x {
			want[pos+h*j] = float32(v)
		}
		for j, v := range octetEncode(x) {
			src[pos+h*j] = float32(v)
		}
		pos++
	})
	for _, full := range []bool{true, false} {
		for i := range dst {
			dst[i] = 9999
		}
		if full {
			splitOctetsFull(dst, src, h, nil)
		} else {
			slow := splitOctets(dst, src, h, valid)
			if slow == 0 || slow >= h {
				t.Fatal("unexpected slow lane count", slow)
			}
		}
		for i, v := range dst {
			if v != want[i] {
				t.Fatal(i, i%h, v, want[i], full)
			}
		}
	}
}

func checkOctets(t *testing.T, r *rowData, p *octetPlan, w *rowWork, j int, mode octetMode) int {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	n := p.run(w.dst, w.expanded, mode)
	for i, v := range r.want[j] {
		if w.dst[i] != float32(v) {
			t.Fatal(r.m, r.k, r.n, j, mode, i, w.dst[i], v)
		}
	}
	return n
}
func TestOctetsProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	good, bad := 0, 0
	for trial := range 24 {
		k := []int{1, 252, 320, 331}[trial%4]
		m, n := 1+trial%7, 8*(1+(trial*7)%41)
		r := drawRows(rectCase{"octets", m, k, n, uint64(46984 + trial)})
		if trial%3 != 0 {
			for i := range r.a {
				r.a[i] = int8(1 - 2*((i/k)%2))
			}
			for j, b := range r.b {
				for i := range b {
					sign := int8(1 - 2*((i%n+j)%2))
					if j == 1 && i/n >= k/2 {
						sign = -sign
					}
					if j == 2 {
						sign = 1
					}
					b[i] = sign
				}
			}
			r.reference()
		}
		w := r.work(m)
		for j := range r.b {
			p := r.octetsPlan(j)
			for mode := octetShort; mode <= octetInteger; mode++ {
				count := checkOctets(t, r, p, w, j, mode)
				if mode == octetShort {
					good += m*p.h - count
					bad += count
				}
			}
		}
	}
	if min(good, bad) == 0 {
		t.Fatal(good, bad)
	}
}
func TestOctetsStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_OCTETS") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("octets-work,case,seed,m,k,n,right,method,macs,pair_macs,five_macs,groups,exceptions,left_scalars,right_scalars,scratch_scalars")
	for _, tc := range octetsCases() {
		r := drawRows(tc)
		w := r.work(r.m)
		for j := range r.b {
			p := r.octetsPlan(j)
			for i, name := range []string{"octets", "full", "integer"} {
				count := checkOctets(t, r, p, w, j, octetMode(i))
				terms := int64(r.m) * int64(r.k) * int64(r.n)
				fmt.Printf("octets-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, terms*3/8, terms/2, terms*2/5, r.m*p.h, count, len(w.expanded), len(p.packed), len(p.scratch)+len(p.good))
			}
		}
		runtime.GC()
	}
}
