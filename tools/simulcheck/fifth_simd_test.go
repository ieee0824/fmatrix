//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
)

func checkFifthAnswer(t *testing.T, r *rowData, p *fifthPlan, w *rowWork, j int, one bool) fifthStats {
	t.Helper()
	k, h := p.k, p.h
	left, right := w.left[:p.half*k], w.right[:4*h*k]
	for i := range left {
		left[i] = 9999
	}
	for i := range right {
		right[i] = 9999
	}
	for i := range w.dst {
		w.dst[i] = 9999
	}
	p.table.expandLeft(left, p.left)
	p.table.expandRight(right, p.right[j], h)
	v := p.table.rule
	for i, x := range left {
		if int(x) != int(r.a[i])+v.a*int(r.a[i+len(left)]) {
			t.Fatal("left", i)
		}
	}
	for i, x := range right {
		pos := (i/(4*h))*(5*h) + i%(4*h)
		b := r.b[j]
		if int(x*scaledBack) != int(b[pos])+v.b*int(b[pos+h]) {
			t.Fatal("right", i)
		}
	}
	s := p.run(j, w.dst, left, right, one)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatal("fifth", r.m, k, r.n, j, i, one, x, w.dst[i], s)
		}
	}
	if s.alerts < s.broken || s.bad < s.broken || s.bad > 4*s.broken || s.dots != 5*s.broken {
		t.Fatal(s)
	}
	return s
}

func TestFifthProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(23191, 415))
	anyBroken, anyFinite := 0, 0
	for trial := range 45 {
		m, n := 2*(1+rng.IntN(9)), 5*(1+rng.IntN(85))
		k := []int{1, 511, 512, 513, 768, 769, 1024, 1025, 1152}[trial%9]
		if trial < 3 {
			m = 2
		}
		r := drawRows(rectCase{"fifth", m, k, n, uint64(53170 + trial)})
		if trial%3 == 0 || trial%3 == 2 {
			for i := range r.a {
				r.a[i] = int8(1 - 2*((i/k)%2))
			}
			for j, b := range r.b {
				for i := range b {
					sign := int8(1 - 2*((i%n+j)%2))
					if j == 2 && i/n >= k/2 {
						sign = -sign
					}
					b[i] = sign
				}
			}
			r.reference()
		}
		w, p := r.work(r.m), r.fifthPlan()
		if len(p.left) != 2*((k*m/2+4)/5) || len(p.right[0]) != k*n/5 {
			t.Fatal("storage", k, m, n)
		}
		for j := range r.b {
			for _, one := range []bool{true, false} {
				s := checkFifthAnswer(t, r, p, w, j, one)
				anyBroken += s.broken
				anyFinite += p.h*p.half - s.broken
			}
		}
	}
	if min(anyFinite, anyBroken) == 0 {
		t.Fatal(anyFinite, anyBroken)
	}
}

func TestFifthCorrectEndpoint(t *testing.T) {
	// Feed the recheck a valid low digit and a provisional upper
	// digit shifted by a. The four finite edges must suffice.
	p := &fifthPlan{h: 1, table: makeFifthTables(1152), good: []int32{0}}
	v := p.table.rule
	x, y := [5]float32{12}, [5]float32{float32(v.a - 47)}
	z := [4]float32{float32(12-47*v.a) * scaledUnit}
	var s fifthStats
	p.repair(0, nil, x[:], y[:], z[:], &s)
	if s.alerts != 1 || s.dots != 0 || x != [5]float32{12} || y != [5]float32{-47} {
		t.Fatal(s, x, y)
	}
}

func TestFifthStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_FIFTH") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("fifth-work,case,seed,m,k,n,right,method,a,b,macs,pair_macs,left_bytes,right_bytes,left_scalars,right_scalars,scratch_scalars,alerts,bad,broken,dots")
	for _, tc := range fifthCases() {
		r := drawRows(tc)
		p, w := r.fifthPlan(), r.work(r.m)
		checkScaledKernel(t, p.half, p.k, 4*p.h)
		for j := range r.b {
			var prev fifthStats
			for i, name := range []string{"fifth", "one"} {
				s := checkFifthAnswer(t, r, p, w, j, i == 1)
				if i == 1 && prev != s {
					t.Fatal(prev, s)
				}
				prev = s
				v := p.table.rule
				terms := int64(r.m) * int64(r.k) * int64(r.n)
				fmt.Printf("fifth-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, v.a, v.b, terms*2/5, terms/2, len(p.left), len(p.right[j]), p.half*p.k, 4*p.h*p.k, len(p.scratch), s.alerts, s.bad, s.broken, s.dots)
			}
		}
		runtime.GC()
	}
}
