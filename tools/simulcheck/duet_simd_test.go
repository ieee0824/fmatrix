//go:build goexperiment.simd

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/single"
)

func checkDuetAnswer(t *testing.T, r *rowData, p *duetPlan, w *rowWork, j int, one bool) duetStats {
	t.Helper()
	k, h := p.k, p.h
	left, right := w.left[:p.m*k], w.right[:2*h*k]
	for i := range left {
		left[i] = 9999
	}
	for i := range right {
		right[i] = 9999
	}
	for i := range w.dst {
		w.dst[i] = 9999
	}
	readPlain(left, p.left)
	p.table.expandRight(right, p.right[j], h)
	for i, x := range left {
		if x != float32(r.a[i]) {
			t.Fatal("duet left", i)
		}
	}
	for i, x := range right {
		pos := (i/(2*h))*(5*h) + i%h
		side := (i / h) % 2
		b := r.b[j]
		v := p.table.rule
		z := int(b[pos+2*side*h]) + v.q*(int(b[pos+4*h])+(v.g+side)*int(b[pos+(2*side+1)*h]))
		if x*scaledBack != float32(z) {
			t.Fatal("duet right", i, x, z)
		}
	}
	s := p.run(j, w.dst, left, right, one)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatal("duet", r.m, k, r.n, j, i, one, x, w.dst[i], s)
		}
	}
	if s.rows > s.groups || s.bad < s.groups || s.bad > 2*s.groups || s.dots != 5*s.groups {
		t.Fatal(s)
	}
	return s
}

func TestDuetProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(43325, 18))
	damaged, good := 0, 0
	for trial := range 54 {
		m, n := 1+rng.IntN(19), 5*(1+rng.IntN(85))
		k := []int{1, 511, 512, 513, 768, 769, 1024, 1152, 1536, 1792, 2047}[trial%11]
		if trial < 4 {
			m = 1
		}
		r := drawRows(rectCase{"duet", m, k, n, uint64(81240 + trial)})
		if trial%3 != 1 {
			for i := range r.a {
				r.a[i] = int8(1 - 2*((i/k)%2))
			}
			for j, b := range r.b {
				for i := range b {
					sign := int8(1 - 2*((i%n+j)%2))
					if j == 1 && i/n >= k/2 {
						sign = -sign
					}
					if j == 2 && i%n >= 2*(n/5) {
						sign = 0
					}
					if j == 3 && i%n < 2*(n/5) {
						sign = 0
					}
					b[i] = sign
				}
			}
			r.reference()
		}
		w, p := r.work(r.m), r.duetPlan()
		if len(p.left) != (k*m+4)/5 || len(p.right[0]) != k*n/5 {
			t.Fatal("storage", k, m, n)
		}
		for j := range r.b {
			for _, one := range []bool{true, false} {
				s := checkDuetAnswer(t, r, p, w, j, one)
				damaged += s.groups
				good += m*p.h - s.groups
			}
		}
	}
	if min(good, damaged) == 0 {
		t.Fatal(good, damaged)
	}
}

func TestDuetStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_DUET") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("duet-work,case,seed,m,k,n,right,method,q,g,period,macs,pair_macs,left_bytes,right_bytes,left_scalars,right_scalars,scratch_scalars,rows,bad,groups,dots")
	for _, tc := range duetCases() {
		r := drawRows(tc)
		p, w := r.duetPlan(), r.work(r.m)
		checkScaledKernel(t, p.m, p.k, 2*p.h)
		checkScaledKernel(t, p.m/2, p.k, 4*p.h)
		for j := range r.b {
			var prev duetStats
			for i, name := range []string{"duet", "one"} {
				s := checkDuetAnswer(t, r, p, w, j, i == 1)
				if i == 1 && prev != s {
					t.Fatal(prev, s)
				}
				prev = s
				v := p.table.rule
				terms := int64(r.m) * int64(r.k) * int64(r.n)
				fmt.Printf("duet-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, v.q, v.g, v.g*(v.g+1), terms*2/5, terms/2, len(p.left), len(p.right[j]), p.m*p.k, 2*p.h*p.k, len(p.scratch), s.rows, s.bad, s.groups, s.dots)
			}
		}
		runtime.GC()
	}
}
