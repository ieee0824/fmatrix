//go:build darwin || linux

package main

import (
	"slices"
	"testing"

	"fmatrix/internal/single"
	"fmatrix/internal/tritcarry"
)

func TestRescueControls(t *testing.T) {
	defer single.Start()()
	for _, n := range []int{1, 2} {
		var sparse []int8
		for _, band := range rescueBands {
			s := shape{band, 40, 128, n}
			x := makeInput(s, rescueSeed)
			p := checked(tritcarry.PackColumns(x.a, s.m, s.k, tritcarry.Lookup28, false))
			l := checked(p.CheckLinear28())
			r := checked(p.CheckRepair28(repairCap(x)))
			o := checked(tritcarry.PackOrient28(x.a, s.m, s.k))
			g, h, j := o.Blocks()
			if before, _ := l.Blocks(); g < before || h != 4 || j > 2*g {
				t.Fatal(s, before, g, h, j)
			}
			switch band {
			case "few4", "triple15":
				if g != h {
					t.Fatal(s, g)
				}
			case "clash5", "triple16":
				if g != 0 {
					t.Fatal(s, g)
				}
			case "lastmiss":
				if count, lookup := r.Events(); lookup || count != h {
					t.Fatal(s, count, lookup)
				}
			case "iid05", "iid10", "iid20":
				for i, v := range sparse {
					if v != 0 && v != x.a[i] {
						t.Fatal("density mismatch", i)
					}
				}
				sparse = x.a
			}
			engines := map[string]*engine{}
			for _, name := range methods(s, false) {
				e := scheduledEngine(x, name, engines)
				engines[name] = e
				e.verify(x)
				if name == "repair" || name == "linear" || name == "orient" || name == "copyorient" || name == "orientlookup" || name == "signedcsr" {
					if e.scratch != 0 || &e.c[0] != &engines["look40"].c[0] {
						t.Fatal(s, name)
					}
					if testing.AllocsPerRun(2, func() { e.batch(1) }) != 0 {
						t.Fatal("product allocated", s, name)
					}
				}
			}
			for _, name := range []string{"repair", "orient", "orientlookup", "copyorient", "signedcsr", "linear", "look40"} {
				engines[name].pack()
				for _, other := range []string{"repair", "orient", "orientlookup", "copyorient", "linear", "look40", "signedcsr"} {
					engines[other].verify(x)
				}
			}
			for name, size := range map[string]int{"linear": l.Bytes(), "repair": r.Bytes(), "orient": o.Bytes(), "copyorient": o.Bytes(), "orientlookup": o.Bytes()} {
				if int(engines[name].left) != size {
					t.Fatal(s, name, size)
				}
			}
		}
	}
}

func TestSignedCSR(t *testing.T) {
	for _, k := range []int{1, 3, 4, 5, 128, 65408, 65536} {
		const m = 6
		a := make([]int8, m*k)
		for i := range k {
			a[k+i] = 1
			a[2*k+i] = -1
			a[3*k+i] = int8(1 - 2*(i%2))
			a[4*k+i] = int8(i%3) - 1
		}
		a[6*k-1] = -1
		p := packSignedCSR(a, m, k)
		for _, n := range []int{1, 2} {
			b, c := make([]int8, k*n), make([]int32, m*n)
			for j := range b {
				b[j] = int8(j * 17)
				if j%7 == 0 {
					b[j] = -128
				}
			}
			keep := slices.Clone(b)
			want := reference(a, b, shape{"check", m, k, n})
			p.mul(c, b, n)
			if !slices.Equal(want, c) || !slices.Equal(keep, b) {
				t.Fatal(k, n, want, c)
			}
		}
	}
	for _, a := range [][]int8{{2}, {-2}, {0, -128}, make([]int8, 65537), nil} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("expected invalid sparse matrix", len(a))
				}
			}()
			packSignedCSR(a, 1, len(a))
		}()
	}
}
