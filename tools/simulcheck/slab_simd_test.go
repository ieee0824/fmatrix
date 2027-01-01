//go:build goexperiment.simd

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func checkSlab(t *testing.T, r *rowData, w *rowWork, p *slabPlan, j int, indexed bool) slabStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	for i := range p.alert {
		p.alert[i] = 123
	}
	for i := range p.raw {
		p.raw[i] = 0.75
	}
	s := p.run(w, j, indexed)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatal(r.m, r.k, r.n, p.width, j, i, x, w.dst[i], s)
		}
	}
	if indexed && s.visits != s.alarms || !indexed && s.visits != s.scans*p.count ||
		s.scans > s.alarms || s.alarms > s.visits || s.unsafe > s.alarms ||
		s.dots < s.alarms+3*s.unsafe || s.dots > 3*s.alarms+s.unsafe || s.changed > 4*s.alarms || s.items > s.dots*p.width || s.items < s.dots {
		t.Fatal("slab counters", p.width, s)
	}
	return s
}

// Count the extra partial dots directly from the true uncompressed
// terms; ignore the packed observation and arithmetic alarm code.
func slabTruth(t *testing.T, r *rowData, p *slabPlan, j int, want slabStats) {
	t.Helper()
	var alarm, scans, unsafe, dots, items int
	for row := range r.m {
		for col := range p.h {
			marked := false
			for l := 0; l < r.k; l += p.width {
				n := min(p.width, r.k-l)
				var x [3]int
				u := 0
				for i := l; i < l+n; i++ {
					a := int(r.a[row*r.k+i])
					u += oddAbs(a)
					for d := range 3 {
						x[d] += a * int(r.b[j][i*r.n+d*p.h+col])
					}
				}
				cnt := 0
				for _, v := range x {
					if u+oddAbs(v) >= 64 {
						cnt++
					}
				}
				if u == 64 {
					unsafe++
					cnt++
				}
				if cnt > 0 {
					alarm++
					marked = true
					dots += cnt
					items += cnt * n
				}
			}
			if marked {
				scans++
			}
		}
	}
	if alarm != want.alarms || scans != want.scans || dots != want.dots || items != want.items || unsafe != want.unsafe {
		t.Fatal(want, scans, alarm, dots, items, unsafe)
	}
}

func TestSlabProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(965, 8757))
	var wide, changed, alarms int
	for trial := range 52 {
		k := []int{1, 31, 32, 33, 48, 56, 63, 64, 65, 129, 512, 1025, 2047}[trial%13]
		m, n := 1+rng.IntN(7), 4*(1+rng.IntN(65))
		if trial == 12 {
			n = 4 * 65
		}
		r := drawRows(rectCase{"slab", m, k, n, uint64(98531 + trial)})
		if trial%3 == 1 || trial == 12 {
			for i := range r.a {
				r.a[i] = int8(1 - 2*(i/k%2))
				if i/k%3 == 2 && i%k%64 == 63 {
					r.a[i] = 0
				}
			}
			for j, b := range r.b {
				for i := range b {
					b[i] = int8(1 - 2*((i%n+j)%2))
				}
			}
			r.reference()
		}
		w, masks, packed := r.tripleWork(), r.supports(), r.slabPacked()
		for _, width := range []int{32, 48, 56, 64} {
			p := r.slabs(width, 3, masks, &packed)
			for j := range r.b {
				s := checkSlab(t, r, w, p, j, false)
				if j == 0 {
					slabTruth(t, r, p, j, s)
				}
				wide += s.unsafe
				changed += s.changed
				alarms += s.alarms
				if p.count <= 32 {
					si := checkSlab(t, r, w, p, j, true)
					si.visits = s.visits
					if si != s {
						t.Fatal("block flags", s, si)
					}
				}
			}
		}
	}
	if min(wide, changed, alarms-wide) == 0 {
		t.Fatal(wide, changed, alarms)
	}
}

func TestSlabStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_SLAB") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("slab-work,case,seed,m,k,n,right,method,width,rows,blocks,calls,macs,pair_macs,raw_bytes,read_values,scans,visits,alarms,unsafe,dots,items,changed")
	for _, tc := range slabCases() {
		r := drawRows(tc)
		w, masks, packed := r.tripleWork(), r.supports(), r.slabPacked()
		var ref [benchpair.Changes]slabStats
		for _, size := range slabSizes {
			p := r.slabs(size.width, size.rows, masks, &packed)
			calls := p.count * ((r.m + p.rows - 1) / p.rows)
			mac := int64(p.h) * int64(p.k) * int64(p.m)
			for j := range r.b {
				s := checkSlab(t, r, w, p, j, size.name == "indexed")
				if size.name == "slab" {
					ref[j] = s
				} else if p.width == 64 {
					alt := s
					alt.visits = ref[j].visits
					if alt != ref[j] {
						t.Fatal(size, tc, j, s, ref[j])
					}
				}
				fmt.Printf("slab-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					tc.name, tc.seed, p.m, p.k, r.n, j, size.name, p.width, p.rows, p.count, calls, mac, 2*mac, 4*len(p.raw), p.h*p.m*p.count,
					s.scans, s.visits, s.alarms, s.unsafe, s.dots, s.items, s.changed)
			}
		}
		runtime.GC()
	}
}
