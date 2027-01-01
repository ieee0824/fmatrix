//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
)

func checkScaledAnswer(t *testing.T, r *rowData, w *rowWork, p *scaledPlan, j int, mode scaledMode, pair []float32) scaledStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	for i := range p.delta {
		p.delta[i] = 9999
	}
	s := p.run(r, w, j, pair, mode)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatal("scaled", r.m, r.k, r.n, j, i, mode, x, w.dst[i], s)
		}
	}
	if s.alerts > r.m*p.q || s.badCheck > s.alerts || s.badMain > p.h*r.m ||
		s.repaired > s.alerts || mode == scaledWhole && s.repaired > 0 || s.dots > r.m*r.n ||
		s.badMain*3 > s.dots || s.alerts == 0 && s.dots != 0 {
		t.Fatal(s)
	}
	return s
}

// The BLAS API alone does not specify every intermediate operation.
// Reject a kernel which saturates, suppresses overflow, or multiplies
// cached nonfinite entries of C by zero. These finite probes do not
// establish an implementation contract for arbitrary BLAS libraries.
func checkScaledKernel(t *testing.T, m, k, n int) {
	a, b, c := make([]float32, m*k), make([]float32, k*n), make([]float32, m*n)
	for i := range a {
		a[i] = float32(1 - 2*((i/k)%2))
	}
	for i := range c {
		c[i] = float32(math.Inf(1))
	}
	const peak = 1<<24 - 1
	for i := range n {
		for j := range k {
			val := 0
			switch i % 6 {
			case 0:
				if j == 0 {
					val = peak
				}
			case 1:
				if j == 0 {
					val = peak
				} else if j == k-1 {
					val = 1
				}
			case 2:
				if j == 0 {
					val = -peak
				} else if j == 1 {
					val = -2
				}
			case 3:
				val = 1
			case 4:
				val = -1
			case 5:
				if j == 0 {
					val = -peak
				} else if j < k/2+1 {
					val = 2
				}
			}
			b[j*n+i] = float32(val) * scaledUnit
		}
	}
	single.SGEMM(c, a, b, m, k, n, k)
	for i, v := range c {
		index := i % n % 6
		if index == 1 || index == 2 {
			if !math.IsInf(float64(v), (3-2*index)*(1-2*((i/n)%2))) {
				t.Fatalf("overflow suppressed or bad sign at %v: %g", i, v)
			}
			continue
		}
		want := [...]int{peak, 0, 0, k, -k, -peak + 2*(k/2)}
		if v != (float32(want[index]*(1-2*((i/n)%2))) * scaledUnit) {
			t.Fatalf("nonfinite accumulator or inaccurate finite value at %v: %g", i, v)
		}
	}
}

func TestScaledKernel(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, n := range []int{7, 31, 544, 560, 576} {
		checkScaledKernel(t, 19, 512, n)
	}
}

func TestScaledProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(591, 1337))
	var ok, alt, changes int
	for trial := range 65 {
		k := []int{1, 511, 512, 513, 768, 769, 1024, 1025, 1152}[trial%9]
		n := 3 * (1 + rng.IntN(315))
		if trial%8 == 5 {
			n--
		}
		if trial < 9 {
			n = 1536
		}
		r := drawRows(rectCase{"scaled", 1 + rng.IntN(17), k, n, uint64(91731 + trial)})
		if trial%7 == 2 {
			for i := range r.a {
				r.a[i] = int8(1 - 2*((i/k)%2))
			}
			for j, b := range r.b {
				for i := range b {
					b[i] = int8(1 - 2*((i%n+j)%2))
				}
			}
			r.reference()
		}
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			pair := axisFold(w.b[j], k, n)
			for mode := scaledTop; mode <= scaledWhole; mode++ {
				p := r.scaledPlan(j, m, mode >= scaledStress)
				s := checkScaledAnswer(t, r, w, p, j, mode, pair)
				if s.fallback {
					alt++
				} else {
					ok++
				}
				changes += s.alerts
			}
		}
	}
	if min(ok, alt, changes) == 0 {
		t.Fatal(ok, alt, changes)
	}
}

func TestScaledRepairs(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, k := range []int{512, 768, 1024, 1152} {
		const h, n = 512, 1536
		r := drawRows(rectCase{"scaled", 3, k, n, 91805})
		v := scaledChoice(k, false)
		q := ((h+v.g-1)/v.g + 15) &^ 15
		for i := range r.a {
			r.a[i] = int8(1 - (i / k))
		}
		for j, b := range r.b {
			clear(b)
			sign := int8(1 - 2*(j%2))
			// A nonfinite primary, a nonfinite auxiliary entry, an
			// ordinary carry, and both a carry and overflow in a lane.
			for i := range k {
				b[i*n+2*h] = sign
				b[i*n+2*h+3] = -sign
			}
			_, limit := v.limits()
			for l := range min(k, limit) {
				for i := 1; i < h; i += q {
					b[l*n+h+i] = sign
				}
			}
			for l := range v.c/2 + 1 {
				b[l*n+h+2] = sign
				b[l*n+h+q+3] = sign
			}
		}
		r.reference()
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			p, pair := r.scaledPlan(j, m, false), axisFold(w.b[j], k, n)
			for mode := scaledTop; mode <= scaledNormal; mode++ {
				s := checkScaledAnswer(t, r, w, p, j, mode, pair)
				if s.fallback || s.badMain != 4 || s.badCheck != 2 || s.alerts != 8 || s.repaired != 2 || s.disagree != 2 {
					t.Fatal(k, j, mode, s)
				}
			}
		}
	}
}

// Deliberately inject unordered results at SIMD offsets and in
// the tail. No max-number reduction may hide a quiet NaN.
func TestScaledUnordered(t *testing.T) {
	for _, k := range []int{512, 768, 1024, 1152} {
		for _, q := range []int{1, 15, 16, 17, 32, 67} {
			v := scaledChoice(k, false)
			h := v.g * q
			p := &scaledPlan{h: h, q: q, rule: v, delta: make([]float32, q)}
			for i := range v.g {
				p.beta[i] = -scaledUnit * float32(v.weights[i])
			}
			src, dst := make([]float32, h+q), make([]float32, 3*h)
			for _, x := range []float32{float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN())} {
				for _, index := range []int{0, q - 1, h - q, h - 1, h, h + q - 1} {
					src[index] = x
					for _, split := range []func(*scaledPlan, []float32, []float32) bool{splitScaledTop, splitScaledNormal} {
						clear(p.delta)
						if !split(p, dst, src) || p.delta[index%q] == 0 {
							t.Fatal(k, q, index, x)
						}
					}
					src[index] = 0
				}
			}
		}
	}
}

func TestScaledStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_SCALED") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	for _, k := range []int{512, 768, 1024, 1152} {
		width := 512 + ((512+scaledChoice(k, false).g-1)/scaledChoice(k, false).g+15)&^15
		checkScaledKernel(t, 1536, k, width)
	}
	fmt.Println("scaled-work,case,seed,m,k,n,right,method,b,c,checks,macs,pair_macs,pending,intersections,alerts,bad_main,bad_check,bad_sum,disagree,repaired,dots,fallback,root_min,root_max")
	for _, tc := range scaledCases() {
		r := drawRows(tc)
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			pair := axisFold(w.b[j], r.k, r.n)
			main, stress := r.scaledPlan(j, m, false), r.scaledPlan(j, m, true)
			var prior scaledStats
			for i, name := range []string{"scaled", "normal", "stress", "full"} {
				p := main
				if i >= 2 {
					p = stress
				}
				s := checkScaledAnswer(t, r, w, p, j, scaledMode(i), pair)
				if i == 1 && prior != s {
					t.Fatal("normal", tc, j, prior, s)
				}
				if i == 3 && (s.alerts != prior.alerts || s.badMain != prior.badMain || s.dots < prior.dots) {
					t.Fatal("whole", tc, j, prior, s)
				}
				prior = s
				v := p.rule
				width := p.width
				if s.fallback {
					width = r.n / 2
				}
				mac := func(n int) int64 { return int64(n) * int64(r.m) * int64(r.k) }
				prob := float64(r.m*p.h) * scaledRootProbability(r.k, v.b, v.c, 1<<24)
				fmt.Printf("scaled-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%.10g,%.10g\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, v.b, v.c, p.q, mac(width), mac(r.n/2), len(p.pending), s.intersections, s.alerts, s.badMain, s.badCheck, s.badSum, s.disagree, s.repaired, s.dots, s.fallback, prob, 2*prob)
			}
		}
		runtime.GC()
	}
}
