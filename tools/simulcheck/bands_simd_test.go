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

func checkBandResult(t *testing.T, r *rowData, w *rowWork, p *bandPlan, j int, pair []float32, wide bool) bandStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	for i := range p.flags {
		p.flags[i] = 9999
	}
	s := p.run(r, w, j, pair, wide)
	for i, want := range r.want[j] {
		if w.dst[i] != float32(want) {
			t.Fatal("bands", r.m, r.k, r.n, j, i, wide, want, w.dst[i], s)
		}
	}
	if s.fallback != (p.width == 0) || s.alerts > p.q*r.m || s.checks+s.unresolved != s.bypass || s.bypass > s.alerts ||
		s.attempts != s.certified+s.unresolved || s.byWeight > s.certified || s.attempts > s.raw+s.digits ||
		s.words < s.intersections || s.words > s.intersections*((r.k+63)/64) ||
		s.dots < 3*s.bypass || s.dots > 3*p.r.g*s.bypass || s.dots > r.m*r.n {
		t.Fatal("counters", s)
	}
	return s
}

func TestBandProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(579, 71671))
	var fixed, checked, alt, exc int
	for trial := range 100 {
		k := []int{1, 511, 512, 513, 767, 768, 769, 1024, 1025, 1152}[trial%10]
		n := 3 * (1 + rng.IntN(296))
		if trial%6 == 3 {
			n--
		}
		if trial < 10 {
			n = 1536
		}
		r := drawRows(rectCase{"bands", 1 + rng.IntN(12), k, n, uint64(83563 + trial)})
		if trial%7 == 2 {
			for i := range r.a {
				r.a[i] = int8(1 - 2*((i/k)%2))
			}
			for j, b := range r.b {
				for i := range b {
					if i/n < 2*k/3 {
						b[i] = int8(1 - 2*((i%n+j)%2))
					} else {
						b[i] = 0
					}
				}
			}
			r.reference()
		}
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			pair := axisFold(w.b[j], k, n)
			for _, aligned := range []bool{false, true} {
				p := r.bandPlan(j, m, aligned)
				if p.width == 0 {
					alt++
				} else if p.fixedDigits {
					fixed++
				} else {
					checked++
				}
				for _, wide := range []bool{false, true} {
					exc += checkBandResult(t, r, w, p, j, pair, wide).bypass
				}
			}
		}
	}
	if min(fixed, checked, alt, exc) == 0 {
		t.Fatal(fixed, checked, alt, exc)
	}
}

// Two low carries cancel in the check with the same raw observations.
func TestBandFalseZero(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, n := range []int{18, 1536} {
		const k = 1024
		h := n / 3
		r := drawRows(rectCase{"collision", 3, k, n, 79554})
		for i := range r.a {
			r.a[i] = int8(1 - 2*(i/k%2))
		}
		for _, aligned := range []bool{false, true} {
			q := r.bandPlan(0, r.supports(), aligned).q
			if q == 0 {
				t.Fatal("setup")
			}
			for j, b := range r.b {
				clear(b)
				for l := range 804 {
					if j == 0 || l < 803 {
						b[l*n] = 1
					}
					if l < 4 {
						b[l*n+h] = -1
					}
					if l < 201 {
						b[l*n+q] = -1
					}
					if l == 0 {
						b[l*n+h+q] = 1
					}
				}
			}
			r.reference()
			w, m := r.tripleWork(), r.supports()
			for j := range r.b {
				p := r.bandPlan(j, m, aligned)
				if p.q != q {
					t.Fatal("setup", q, p.q)
				}
				for _, wide := range []bool{false, true} {
					s := checkBandResult(t, r, w, p, j, nil, wide)
					if s.unresolved != 3 || s.bypass != 3 || s.checks != 0 || s.words == 0 {
						t.Fatal(n, j, wide, s)
					}
				}
			}
		}
	}
}

func TestBandTargeted(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	const k, h = 1024, 512
	r := drawRows(rectCase{"target", 4, k, h * 3, 80412})
	clear(r.a)
	for i := range k {
		if i < 820 {
			r.a[i] = 1
		}
		if i < 160 {
			r.a[k+i] = 1
		}
		if i >= 400 {
			r.a[2*k+i] = 1
		}
		if i < 100 {
			r.a[3*k+i] = 1
		}
	}
	for _, b := range r.b {
		clear(b)
		for l := range 820 {
			b[l*3*h] = 1
			if l < 750 {
				b[l*3*h+1] = 1
			}
			if l < 699 {
				b[l*3*h+2] = 1
			}
			b[l*3*h+3+2*h] = 1
		}
	}
	r.reference()
	w, m := r.tripleWork(), r.supports()
	for j := range r.b {
		p := r.bandPlan(j, m, true)
		if p.width == 0 {
			t.Fatal("fallback")
		}
		for _, wide := range []bool{false, true} {
			s := checkBandResult(t, r, w, p, j, nil, wide)
			if min(s.raw, s.digits, s.byWeight, s.words, s.checks, s.unresolved) == 0 {
				t.Fatal(s)
			}
		}
	}
}

func TestBandsStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_BANDS") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("bands-work,case,seed,m,k,n,right,method,b,c,p,q,g,checks,macs,pair_macs,terms,updates,fixed,alerts,mismatch,raw,digits,attempts,by_weight,certified,intersections,words,unresolved,bypass,dots,stripe_checks,lanes_checks,broad_checks")
	for _, tc := range bandsCases() {
		r := drawRows(tc)
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			stripe := r.stripe(j, 12)
			lanes, broad := r.lanePlan(j, m, false), r.lanePlan(j, m, true)
			if stripe.width == 0 || lanes.stripePlan == nil || broad.stripePlan == nil {
				t.Fatal("control fallback")
			}
			for i, name := range []string{"bands", "single", "narrow"} {
				p := r.bandPlan(j, m, i != 2)
				if p.width == 0 {
					t.Fatal("band fallback", tc, j, name)
				}
				s := checkBandResult(t, r, w, p, j, nil, i != 1)
				v := p.r
				terms := 0
				for pos := range p.h {
					g := pos / p.q
					if v.low[g] != 0 {
						terms++
					}
					if v.mid[g] != 0 {
						terms++
					}
				}
				mac := func(width int) int64 { return int64(r.m) * int64(r.k) * int64(width) }
				fmt.Printf("bands-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, v.b, v.c, v.p, v.q, v.g, p.q, mac(p.width), mac(r.n/2), terms, terms-p.q, p.fixedDigits,
					s.alerts, s.checks, s.raw, s.digits, s.attempts, s.byWeight, s.certified, s.intersections, s.words, s.unresolved, s.bypass, s.dots, stripe.q, lanes.q, broad.q)
			}
		}
		runtime.GC()
	}
}
