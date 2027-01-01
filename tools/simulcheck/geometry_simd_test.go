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

func prepareGeoTest(r *rowData, w *rowWork) *geoInputs {
	g := gramScratch{make([]float32, r.k*max(2*r.m/3, r.n)), make([]float32, r.k*r.k)}
	in := r.geoInputs()
	in.prepareLeft(r, w, g)
	for j := range r.b {
		in.prepareRight(r, w, g, j)
	}
	return in
}

func checkGeoAnswer(t *testing.T, r *rowData, w *rowWork, p *geoPlan, in *geoInputs, j int, local bool) geoStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = -3333
	}
	st := p.run(r, w, in, j, local)
	for i, z := range r.want[j] {
		if w.dst[i] != float32(z) {
			t.Fatal("geometry answer", r.m, r.k, r.n, p.channels, j, i, w.dst[i], z, st)
		}
	}
	if !p.fallback {
		var expected int64
		for _, v := range r.want[j][:2*(r.m/3)*r.n] {
			expected += int64(v) * int64(v)
		}
		if st.expected != expected || st.energy > expected || st.initial > st.energy || st.fallback != (st.energy != expected) {
			t.Fatal("geometry energy", st, expected)
		}
		if !local && (st.probes > 0 || st.changed > 0) {
			t.Fatal("disabled probes", st)
		}
	}
	return st
}

func TestGeoProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	gen := rand.New(rand.NewPCG(745313, 45897))
	var count, fallback, scans, wide, nearest, changed int
	for trial := range 36 {
		m, k, n := 12*(1+gen.IntN(4)), 1+gen.IntN(250), 1+gen.IntN(270)
		if trial%3 == 0 {
			n = 256
		}
		if trial%6 == 0 {
			k = 1024
		}
		if trial%12 == 0 {
			k = 600
		}
		if trial%7 == 0 {
			m++
		}
		if trial == 1 || trial == 2 {
			m = trial
		}
		r := drawRows(rectCase{"geometry", m, k, n, uint64(41928 + trial)})
		if trial%4 == 0 {
			for i := range r.a {
				r.a[i] = 1
			}
			for j, b := range r.b {
				for i := range b {
					b[i] = 1 - 2*int8(i%n%2)
					if j == 0 && i/n >= 98 {
						b[i] = 0
					}
				}
			}
			r.reference()
		}
		w := r.tripleWork()
		in := prepareGeoTest(r, w)
		for _, c := range []int{1, 2, 4} {
			p := r.geometry(c)
			for j := range r.b {
				for _, local := range []bool{true, false} {
					st := checkGeoAnswer(t, r, w, p, in, j, local)
					count++
					if st.fallback {
						fallback++
					}
					scans += st.failed
					wide += st.wide
					nearest += st.nearest
					changed += st.changed
				}
			}
		}
	}
	if min(fallback, scans, wide, nearest, changed) == 0 {
		t.Fatal(count, fallback, scans, wide, nearest, changed)
	}
	t.Log("products, fallback, rescans, wide, nearest, changed", count, fallback, scans, wide, nearest, changed)
}

// Force a large true dot in even a short or otherwise easy product.
// Include exact ties, a mismatch invisible to the probe threshold,
// and a main value that no posterior test should consume.
func TestGeoExceptions(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, tc := range []struct {
		channels int
		values   []int
		event    string
	}{
		{1, []int{98, 0, 0}, "probe"},
		{1, []int{195, 0, 0}, "restart"},
		{1, []int{0, 0, 600}, "range"},
		{2, []int{82, 0, 0, -115, -1, 0}, "tie"},
		{2, []int{0, 0, 116, 0, 0, 0}, "probe"},
		{2, []int{0, 0, 231, 0, 0, 0}, "restart"},
		{2, []int{0, 0, 0, 0, 580, 0}, "range"},
		{4, []int{70, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, "second"},
		{4, []int{-69, -69, -69, 0, 1, 0, 0, 68, 0, 0, 0, 0}, "tie"},
		{4, []int{0, 0, 0, 0, 275, 0, 0, 0, 0, 0, 0, 0}, "restart"},
		{4, []int{0, 0, 0, 0, 0, 0, 0, 0, 580, 0, 0, 0}, "range"},
	} {
		m := len(tc.values)
		const k, n = 640, 144
		r := drawRows(rectCase{"geo-exception", m, k, n, 7192})
		clear(r.a)
		for row, v := range tc.values {
			for l := range oddAbs(v) {
				r.a[row*k+l] = int8(oddSign(v))
			}
		}
		for j, b := range r.b {
			clear(b)
			for l := range k {
				b[l*n+[]int{0, 79, 127, 143}[j]] = 1
			}
		}
		r.reference()
		w := r.tripleWork()
		p, in := r.geometry(tc.channels), prepareGeoTest(r, w)
		for j := range r.b {
			st := checkGeoAnswer(t, r, w, p, in, j, true)
			ok := false
			switch tc.event {
			case "probe":
				ok = st.changed == 1 && !st.fallback
			case "restart":
				ok = st.fallback && st.initial < st.expected
			case "range":
				ok = st.wide == 1 && !st.fallback
			case "tie":
				ok = st.ties == 1 && !st.fallback
			case "second":
				ok = st.nearest == 1 && st.full == 0 && !st.fallback
			}
			if !ok {
				t.Fatal(tc, j, st)
			}
		}
	}
}

func TestGeometryStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_GEOMETRY") != "1" {
		t.Skip("opt-in full study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("geometry-work,case,seed,m,k,n,right,method,channels,macs,pair_macs,gram_macs,gram_terms,expected,initial,energy,failed,wide,nearest,full,ties,probes,changed,fallback,word_pairs")
	for _, tc := range geometryCases() {
		r := drawRows(tc)
		w := r.tripleWork()
		in := prepareGeoTest(r, w)
		for _, c := range []int{1, 2, 4} {
			p := r.geometry(c)
			if p.fallback {
				t.Fatal("unexpected shape or input fallback")
			}
			name := map[int]string{1: "square", 2: "diamond", 4: "octet"}[c]
			for j := range r.b {
				for _, local := range []bool{true, false} {
					if !local && c != 1 {
						continue
					}
					method := name
					if !local {
						method = "retry"
					}
					st := checkGeoAnswer(t, r, w, p, in, j, local)
					main := int64(r.m/3) * int64(r.k) * int64(r.n)
					pair := int64(r.m/2) * int64(r.k) * int64(r.n)
					gram := int64(2*(r.m/3)+r.n) * int64(r.k) * int64(r.k)
					words := (st.wide + st.ties + st.probes) * 3 * c * in.words
					fmt.Printf("geometry-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%d\n",
						tc.name, tc.seed, r.m, r.k, r.n, j, method, c, main, pair, gram, len(in.gramLeft), st.expected, st.initial, st.energy, st.failed, st.wide, st.nearest, st.full, st.ties, st.probes, st.changed, st.fallback, words)
				}
			}
		}
		runtime.GC()
	}
}
