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

func checkMarginAnswer(t *testing.T, r *rowData, w *rowWork, p *marginPlan, j int) marginStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	st := p.run(r, w, j)
	for i, v := range r.want[j] {
		if w.dst[i] != float32(v) {
			t.Fatal("margin answer", r.m, r.k, r.n, j, i, v, w.dst[i], st)
		}
	}
	if st.changed > st.parity || st.parity > 2*st.possible || st.overlap > st.wide || st.direct > 3*st.wide || st.words > st.overlap*((r.k+63)/64) {
		t.Fatal("charges", st)
	}
	return st
}

func TestMarginProduct(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(85234, 5784))
	var fallback, ok, corrected, direct int
	for trial := range 78 {
		m, k, n := 3*(1+rng.IntN(19)), 1+rng.IntN(540), 1+rng.IntN(327)
		if trial%8 == 0 {
			m++
			k = 2047
		}
		if trial%6 == 1 {
			k = 256
		}
		r := drawRows(rectCase{"margin", m, k, n, uint64(4219 + trial)})
		if trial%6 == 1 {
			for i := range r.a {
				r.a[i] = 1
			}
			for j := range r.b {
				for i := range r.b[j] {
					r.b[j][i] = 1 - 2*int8(i%n%2)
					if j == 0 && i/n >= 201 {
						r.b[j][i] = 0
					}
				}
			}
			// Let the first two digits overflow, but not the top.
			for i := range (m / 3) * k {
				r.a[2*(m/3)*k+i] = int8(1 - 2*(i%2))
			}
			r.reference()
		}
		masks, w := r.supports(), r.tripleWork()
		for _, balanced := range []bool{false, true} {
			p := r.margin(masks, balanced)
			for j := range r.b {
				st := checkMarginAnswer(t, r, w, p, j)
				if st.fallback {
					fallback++
				} else {
					ok++
				}
				corrected += st.changed
				direct += st.direct
			}
		}
	}
	if min(ok, fallback, corrected) == 0 {
		t.Fatal(ok, fallback, corrected, direct)
	}
	t.Log("triples, fallback, corrected, direct", ok, fallback, corrected, direct)
}

func TestMarginExceptions(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	const k, n = 384, 271
	r := drawRows(rectCase{"margin", 3, k, n, 93894})
	clear(r.a)
	for l := range 256 {
		r.a[l] = 1
		r.a[k+l], r.a[2*k+l] = int8(1-2*(l%2)), int8(1-2*(l%2))
	}
	for j, b := range r.b {
		clear(b)
		for l := range k {
			sign := int8(1 - 2*(j%2))
			if l < 256 {
				b[l*n] = sign * int8(1-2*(l%2))
			}
			if l >= 128 {
				b[l*n+88] = sign * int8(1-2*(l%2))
			}
			if l < 200 {
				b[l*n+270] = sign
			}
		}
	}
	r.reference()
	p, w := r.margin(r.supports(), false), r.tripleWork()
	for j := range r.b {
		st := checkMarginAnswer(t, r, w, p, j)
		if st.fallback || st.direct != 3 || st.overlap != 1 || st.words != 1 || st.changed != 1 {
			t.Fatal(st, p.groups)
		}
	}
}

func TestMarginStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_MARGIN") != "1" {
		t.Skip("opt-in full study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("margin-work,case,seed,m,k,n,right,method,min_s,sum_s,max_s,min_b,max_b,min_c,max_c,macs,pair_macs,rescans,wide,overlap,words,possible,parity,changed,direct,stripe_checks,aligned_checks")
	for _, tc := range marginCases() {
		r := drawRows(tc)
		w, masks := r.tripleWork(), r.supports()
		for _, balanced := range []bool{false, true} {
			p := r.margin(masks, balanced)
			if len(p.groups) == 0 {
				t.Fatal("unexpected pair fallback", tc.name)
			}
			method := "margin"
			if balanced {
				method = "balance"
			}
			sMin, sSum, sMax, bMin, bMax, cMin, cMax := 999, 0, 0, 999, 0, 999, 0
			for _, t := range p.groups {
				sMin, sSum, sMax = min(sMin, t.s), sSum+t.s, max(sMax, t.s)
				bMin, bMax = min(bMin, t.radix.low), max(bMax, t.radix.low)
				cMin, cMax = min(cMin, t.radix.middle), max(cMax, t.radix.middle)
			}
			for j := range r.b {
				st := checkMarginAnswer(t, r, w, p, j)
				stripe, aligned := r.stripe(j, 12), r.stripe(j, 11)
				main, pair := int64(r.m/3)*int64(r.k)*int64(r.n), int64(r.m/2)*int64(r.k)*int64(r.n)
				fmt.Printf("margin-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", tc.name, tc.seed, r.m, r.k, r.n, j, method,
					sMin, sSum, sMax, bMin, bMax, cMin, cMax, main, pair, st.rescans, st.wide, st.overlap, st.words, st.possible, st.parity, st.changed, st.direct, stripe.q, aligned.q)
			}
		}
		runtime.GC()
	}
}
