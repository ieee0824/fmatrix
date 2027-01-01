//go:build goexperiment.simd

package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/single"
)

func checkCarryAnswer(t *testing.T, r *rowData, w *rowWork, p *carryRows, j int) carryStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	st := p.run(r, w, j)
	for i, v := range r.want[j] {
		if w.dst[i] != float32(v) {
			t.Fatalf("j=%d offset=%d got=%g want=%d", j, i, w.dst[i], v)
		}
	}
	if st.ambiguous > st.suspect || st.changed < st.suspect || st.dots > 2*p.h*r.n {
		t.Fatal(st)
	}
	return st
}

func TestCarryProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	for _, c := range []rectCase{
		{"one", 1, 1, 1, 1}, {"tail", 31, 320, 69, 2}, {"full", 18, 512, 131, 3},
		{"mixed", 59, 768, 64, 4}, {"full", 109, 1024, 67, 5}, {"partial", 41, 1024, 129, 6},
		{"odd", 5, 2047, 3, 7}, {"full", 17, 2047, 127, 8}, {"mix", 75, 640, 17, 9},
	} {
		r := drawRows(c)
		if c.name == "full" || c.name == "partial" {
			for i := range r.a {
				r.a[i] = 1 - 2*int8(i/r.k%2)
				if c.name == "partial" && i%r.k > 682 {
					r.a[i] = 0
				}
			}
			for _, b := range r.b {
				for i := range b {
					b[i] = 1 - 2*int8(i%r.n%2)
				}
			}
			r.reference()
		}
		p, w := r.carryRows(), r.tripleWork()
		for j := range r.b {
			st := checkCarryAnswer(t, r, w, p, j)
			if c.name == "full" && st.changed == 0 {
				t.Fatal(c, st)
			}
			p.pack(r)
			if again := checkCarryAnswer(t, r, w, p, j); again != st {
				t.Fatal(c, st, again)
			}
		}
		methods := makeCarry(r)
		runtime.GC()
		for _, q := range methods {
			if v := testing.AllocsPerRun(1, q.Run); v != 0 {
				t.Fatal(c, q.Name, "allocations", v)
			}
		}
	}
}

func TestCarryStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_CARRY") != "1" || single.BLASSequence == nil {
		t.Skip("opt-in Accelerate input audit")
	}
	defer single.Start()()
	fmt.Println("carry-work,case,seed,m,k,n,right,packets,min_b,max_b,min_m,max_m,peak_input,peak_provisional,macs,pair_macs,checkmacs,suspect,changed,dots,ambiguous,checksuspect,checkchanged,checkdots,widened,spare_dots,spare_ambiguous")
	fmt.Println("carry-packets,case,first,count,b,m,t,u,input_bound,provisional_bound,spare_u,spare_input,spare_provisional")
	for _, c := range carryCases() {
		r := drawRows(c)
		p, check, w := r.carryRows(), r.checkRows(), r.tripleWork()
		spare := r.carryRows()
		widened := spare.widen(r)
		lo, hi, ml, mh, peak, pv := 256, 0, 100, 0, 0, 0
		for group, pk := range p.packets {
			lo, hi = min(lo, pk.b), max(hi, pk.b)
			ml, mh = min(ml, pk.m), max(mh, pk.m)
			in := 0
			for _, v := range p.left[(p.h+group)*c.k:][:c.k] {
				in += oddAbs(int(v))
			}
			seen := (pk.b/2 + 4) * (pk.u + 1) * ((pk.t - 1) / (pk.m - 1))
			peak, pv = max(peak, in), max(pv, seen)
			q := spare.packets[group]
			actual := 0
			for _, v := range spare.left[(p.h+group)*c.k:][:c.k] {
				actual += oddAbs(int(v))
			}
			limit := (q.b/2 + 4) * (q.u + 1) * ((q.t - 1) / (q.m - 1))
			if max(actual, limit) > 1<<24 {
				t.Fatal(c, pk, actual, limit)
			}
			fmt.Printf("carry-packets,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", c.name, pk.first, pk.count, pk.b, pk.m, pk.t, pk.u, in, seen, q.u, actual, limit)
		}
		if peak > 1<<24 || pv > 1<<24 {
			t.Fatal(c, peak, pv)
		}
		rows := check.height + check.packets
		if check.fallback {
			rows = (r.m + 1) / 2
		}
		for j := range r.b {
			st := checkCarryAnswer(t, r, w, p, j)
			extended := checkCarryAnswer(t, r, w, spare, j)
			if extended.suspect != st.suspect || extended.changed != st.changed || extended.ambiguous > st.ambiguous || extended.dots > st.dots {
				t.Fatal(c, st, extended)
			}
			cs := checkRowOracle(t, r, w, check, j)
			kn := int64(c.k * c.n)
			fmt.Printf("carry-work,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
				c.name, c.seed, c.m, c.k, c.n, j, len(p.packets), lo, hi, ml, mh, peak, pv,
				int64(p.h+len(p.packets))*kn, int64((c.m+1)/2)*kn, int64(rows)*kn,
				st.suspect, st.changed, st.dots, st.ambiguous, cs.suspect, cs.changed, cs.dots, widened, extended.dots, extended.ambiguous)
		}
	}
}
