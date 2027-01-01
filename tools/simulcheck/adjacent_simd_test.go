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

func checkAdjacentAnswer(t *testing.T, r *rowData, w *rowWork, p *adjacentPlan, j int, mode adjacentMode, pair []float32) adjacentStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	for i := range p.good {
		p.good[i] = 1
	}
	s := p.run(r, w, j, pair, mode)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatal("adjacent", r.m, r.k, r.n, j, i, mode, x, w.dst[i], s)
		}
	}
	want := s.endpoint + 2*(s.broken+s.bad)
	if mode == adjacentFull {
		want = 8 * s.alerts
	}
	if s.alerts != s.broken+s.endpoint || s.bad < s.broken || s.bad > 3*s.broken || s.dots != want {
		t.Fatal(mode, want, s)
	}
	return s
}

func TestAdjacentProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(531, 9903))
	var good, fail, over int
	for trial := range 64 {
		k := []int{1, 511, 512, 513, 768, 769, 1024, 1025, 1152}[trial%9]
		m, n := 2+2*rng.IntN(8), 4*(1+rng.IntN(150))
		if trial < 9 {
			n = 1536
		}
		if trial%11 == 9 {
			m--
		}
		if trial%11 == 6 {
			n--
		}
		r := drawRows(rectCase{"adjacent", m, k, n, uint64(53170 + trial)})
		if trial%7 == 1 {
			for i := range r.a {
				r.a[i] = int8(1 - 2*((i/k)%2))
			}
			r.reference()
		}
		w, masks := r.tripleWork(), r.supports()
		for _, power := range []bool{false, true} {
			p := r.adjacentPlan(masks, power)
			for j := range r.b {
				pair := axisFold(w.b[j], k, n)
				for mode := adjacentBoth; mode <= adjacentFull; mode++ {
					s := checkAdjacentAnswer(t, r, w, p, j, mode, pair)
					if s.fallback {
						fail++
					} else {
						good++
					}
					over += s.bad
				}
			}
		}
	}
	if min(good, fail, over) == 0 {
		t.Fatal(good, fail, over)
	}
}

// The first upper digit is 450 before inspection and -550 in
// truth. At equality the condition |y0|+W=d must be rejected.
func TestAdjacentEndpoint(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	const m, k, n = 2, 1152, 100
	h := n / 4
	r := drawRows(rectCase{"adjacent", m, k, n, 13113})
	clear(r.a)
	for i := range 576 {
		r.a[i] = 1
	}
	for i := range 550 {
		r.a[k+576+i] = 1
	}
	for j, b := range r.b {
		clear(b)
		for _, col := range []int{0, 7, 8, 16, 24} {
			for i, x := range [4]int{0, 576, -120, 1} {
				for l := range oddAbs(x) {
					sign := int8(1 - 2*(j%2))
					if x < 0 {
						sign = -sign
					}
					b[l*n+i*h+col] = sign
				}
			}
			for i, y := range [4]int{-550, 8, 0, 0} {
				for l := range oddAbs(y) {
					sign := int8(1 - 2*(j%2))
					if y < 0 {
						sign = -sign
					}
					b[(576+l)*n+i*h+col] = sign
				}
			}
		}
	}
	r.reference()
	w, mask := r.tripleWork(), r.supports()
	p := r.adjacentPlan(mask, false)
	for j := range r.b {
		pair := axisFold(w.b[j], k, n)
		for mode := adjacentBoth; mode <= adjacentFull; mode++ {
			s := checkAdjacentAnswer(t, r, w, p, j, mode, pair)
			if s.fallback || s.alerts != 5 || s.endpoint != 5 || s.bad != 0 {
				t.Fatal(j, mode, s)
			}
		}
	}
}

// Set the high right columns independently to break every possible
// subset of the three edges. Exactly one anchor per component.
func TestAdjacentBreaks(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	const m, k, n = 6, 1024, 128
	h := n / 4
	r := drawRows(rectCase{"adjacent", m, k, n, 13114})
	clear(r.a)
	for row := range m / 2 {
		for i := range 640 {
			r.a[row*k+i] = 1
		}
		for i := range 640 {
			r.a[(row+m/2)*k+i] = int8(1 - 2*(row%2))
		}
	}
	for j, b := range r.b {
		clear(b)
		for mask := 1; mask < 8; mask++ {
			for edge := range 3 {
				if mask>>edge&1 == 0 {
					continue
				}
				for i := range 640 {
					b[i*n+mask+(edge+1)*h] = int8(1 - 2*((edge+j)%2))
				}
			}
		}
	}
	r.reference()
	w, ms := r.tripleWork(), r.supports()
	for _, binary := range []bool{false, true} {
		p := r.adjacentPlan(ms, binary)
		for j := range r.b {
			pair := axisFold(w.b[j], k, n)
			for mode := adjacentBoth; mode <= adjacentFull; mode++ {
				s := checkAdjacentAnswer(t, r, w, p, j, mode, pair)
				if s.fallback || s.alerts != 21 || s.broken != 21 || s.bad != 36 {
					t.Fatal(j, mode, s)
				}
			}
		}
	}
}

func TestAdjacentStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_ADJACENT") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("adjacent-work,case,seed,m,k,n,right,method,a,b,d,macs,pair_macs,alerts,bad,broken,endpoint,dots,fallback,tree_min,tree_max")
	for _, tc := range adjacentCases() {
		r := drawRows(tc)
		w, m := r.tripleWork(), r.supports()
		standard, binary := r.adjacentPlan(m, false), r.adjacentPlan(m, true)
		checkScaledKernel(t, r.m/2, r.k, 3*r.n/4)
		for j := range r.b {
			pair := axisFold(w.b[j], r.k, r.n)
			var prev adjacentStats
			for i, name := range []string{"adjacent", "one", "binary", "full"} {
				p := standard
				if i >= 2 {
					p = binary
				}
				s := checkAdjacentAnswer(t, r, w, p, j, adjacentMode(i), pair)
				if i == 1 && s != prev {
					t.Fatal("unroll", s, prev)
				}
				if i == 3 && (s.bad != prev.bad || s.alerts != prev.alerts || s.dots < prev.dots) {
					t.Fatal("repair", s, prev)
				}
				prev = s
				v := adjacentChoice(r.k, i >= 2)
				lo, hi := adjacentRisk(r.k, v)
				entries := int64(r.m) * int64(r.n)
				mac := entries * 3 / 8 * int64(r.k)
				base := entries / 2 * int64(r.k)
				if s.fallback {
					mac = base
				}
				cells := float64(entries * 3 / 8)
				fmt.Printf("adjacent-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%.9g,%.9g\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, v.a, v.b, v.d, mac, base, s.alerts, s.bad, s.broken, s.endpoint, s.dots, s.fallback, lo*cells, hi*cells)
			}
		}
		runtime.GC()
	}
}
