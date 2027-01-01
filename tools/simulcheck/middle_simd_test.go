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

func checkMiddleAnswer(t *testing.T, r *rowData, w *rowWork, p *middlePlan, j int, mode middleMode, pair []float32) middleStats {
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
			t.Fatal("middle", r.m, r.k, r.n, j, i, mode, x, w.dst[i], s)
		}
	}
	maximum := middleLength(r.k)
	if p.nine {
		maximum = 9
	}
	if s.singles+s.unresolved != s.mismatch || s.mismatch > p.q*r.m || s.dots < 2*s.unresolved || s.dots > 2*maximum*s.unresolved ||
		s.dots > 2*p.h*r.m || mode == middleDirect && s.singles != 0 || s.fallback && s.mismatch != 0 {
		t.Fatal("counters", s)
	}
	return s
}

func TestMiddleProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(59, 9927))
	var ok, alt, changes int
	for trial := range 90 {
		k := []int{1, 511, 512, 513, 768, 769, 1024, 1025, 1152}[trial%9]
		n := 3 * (1 + rng.IntN(315))
		if trial%7 == 5 {
			n--
		}
		if trial < 9 {
			n = 1536
		}
		r := drawRows(rectCase{"middle", 1 + rng.IntN(17), k, n, uint64(87401 + trial)})
		if trial%7 == 2 {
			for i := range r.a {
				r.a[i] = int8(1 - 2*((i/k)%2))
			}
			for j, b := range r.b {
				for i := range b {
					if i/n < k/3 {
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
			p, pair := r.middlePlan(j, m), axisFold(w.b[j], k, n)
			for mode := middleSmart; mode <= middleOne; mode++ {
				s := checkMiddleAnswer(t, r, w, p, j, mode, pair)
				if s.fallback {
					alt++
				} else {
					ok++
				}
				changes += s.mismatch
			}
		}
	}
	if min(ok, alt, changes) == 0 {
		t.Fatal(ok, alt, changes)
	}
}

func TestMiddleExceptions(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	const h, n = 512, 1536
	for _, k := range []int{512, 768, 1024, 1152} {
		r := drawRows(rectCase{"middle", 3, k, n, 9483})
		length := middleLength(k)
		step := middleChoice(k, length)[0]
		q := ((h+length-1)/length + 15) &^ 15
		for i := range r.a {
			r.a[i] = int8(1 - 2*((i/k)%2))
		}
		for j, b := range r.b {
			clear(b)
			sign := int8(1 - 2*(j%2))
			for l := range step.b {
				b[l*n] = sign
				b[l*n+2] = sign
				b[l*n+2+q] = sign
			}
			for l := range step.c/2 + 5 {
				b[l*n+1+h] = sign
			}
		}
		r.reference()
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			p := r.middlePlan(j, m)
			if p.q != q {
				t.Fatal(k, p.q)
			}
			for mode := middleSmart; mode <= middleOne; mode++ {
				s := checkMiddleAnswer(t, r, w, p, j, mode, nil)
				if s.mismatch != 9 || mode != middleDirect && (s.singles != 6 || s.unresolved != 3) {
					t.Fatal(k, mode, s)
				}
			}
		}
	}
}

// With all primary values and the check equal to zero, relaxing the
// low carry bound would return an incorrect all-zero output. The
// second case has the same support sizes but fewer common positions.
func TestMiddleIntersections(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	const h, n, k = 512, 1536, 768
	const q = 96
	for trial := range 2 {
		r := drawRows(rectCase{"middle", 1, k, n, 9874})
		clear(r.a)
		for l := range 656 {
			r.a[l+112*trial] = 1
		}
		for _, b := range r.b {
			clear(b)
			for l := range 656 {
				b[l*n] = 1
			}
			for l := range 4 {
				b[l*n+h] = -1
			}
			for l := range 164 {
				b[l*n+q] = -1
			}
			b[h+q] = 1
		}
		r.reference()
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			p := r.middlePlan(j, m)
			if p.q != q || len(p.pending) != 1 {
				t.Fatal("pending", p.q, p.pending)
			}
			pair := axisFold(w.b[j], k, n)
			for mode := middleSmart; mode <= middleOne; mode++ {
				s := checkMiddleAnswer(t, r, w, p, j, mode, pair)
				if s.intersections == 0 || s.fallback != (trial == 0) {
					t.Fatal(trial, s)
				}
			}
		}
	}
}

// Adversarial mass on a primary and a check, respectively.
func TestMiddleMass(t *testing.T) {
	const k, n, h = 512, 1536, 512
	r := drawRows(rectCase{"middle", 1, k, n, 81811})
	for j, b := range r.b {
		clear(b)
		for l := range k {
			if j%2 == 0 {
				b[l*n+2*h] = 1
				b[l*n+h] = 1
			} else {
				for i := 0; i < h; i += 64 {
					b[l*n+h+i] = 1
				}
			}
		}
	}
	m := r.supports()
	for j := range r.b {
		if r.middlePlan(j, m).width != 0 {
			t.Fatal("expected mass fallback", j)
		}
	}
}

func TestMiddleStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_MIDDLE") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("middle-work,case,seed,m,k,n,right,method,checks,macs,pair_macs,updates,pending,intersections,mismatch,singles,unresolved,dots,fallback,stripe_checks,bands_checks")
	for _, tc := range middleCases() {
		r := drawRows(tc)
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			pair := axisFold(w.b[j], r.k, r.n)
			stripe, bands := r.stripe(j, 12), r.bandPlan(j, m, true)
			p := r.middlePlan(j, m)
			for i, name := range []string{"middle", "direct", "one"} {
				s := checkMiddleAnswer(t, r, w, p, j, middleMode(i), pair)
				width, updates := p.width, p.h-p.q
				if s.fallback {
					width, updates = r.n/2, 0
				}
				mac := func(n int) int64 { return int64(n) * int64(r.m) * int64(r.k) }
				fmt.Printf("middle-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%d,%d\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, p.q, mac(width), mac(r.n/2), updates, len(p.pending), s.intersections, s.mismatch, s.singles, s.unresolved, s.dots, s.fallback, stripe.q, bands.q)
			}
		}
		runtime.GC()
	}
}
