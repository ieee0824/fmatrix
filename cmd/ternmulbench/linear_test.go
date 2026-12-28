//go:build darwin || linux

package main

import (
	"slices"
	"testing"

	"fmatrix/internal/single"
)

func TestLinearControls(t *testing.T) {
	defer single.Start()()
	for _, n := range []int{1, 2} {
		var spread *input
		for _, band := range linearBands(80) {
			s := shape{band, 80, 128, n}
			x := makeInput(s, linearSeed)
			a := linearAssessment(x)
			if a.groups != 8 || a.scanned > 2048 || a.scanned < 8 {
				t.Fatal(s, a)
			}
			switch band {
			case "lin2", "lin206":
				if a.eligible != 8 || a.scanned != 2048 || a.runs != 1 {
					t.Fatal(s, a)
				}
			case "linlast":
				if a.eligible != 0 || a.scanned != 2048 || a.runs != 1 {
					t.Fatal(s, a)
				}
			case "linspread":
				spread = x
				if a.eligible != 4 || a.scanned != 2048 || a.runs != 8 {
					t.Fatal(s, a)
				}
			case "lincluster":
				if a.eligible != 4 || a.scanned != 2048 || a.runs != 2 || !slices.Equal(x.b, spread.b) {
					t.Fatal(s, a)
				}
				for i := range 8 {
					j := i/2 + (i%2)*4
					if !slices.Equal(x.a[j*1280:][:1280], spread.a[i*1280:][:1280]) {
						t.Fatal(s, i, j)
					}
					for r := range rights {
						if !slices.Equal(x.want[r][j*10*n:][:10*n], spread.want[r][i*10*n:][:10*n]) {
							t.Fatal(s, i, j, r)
						}
					}
				}
			}
			eng := map[string]*engine{}
			for _, name := range methods(s, false) {
				e := scheduledEngine(x, name, eng)
				eng[name] = e
				if e.linear != nil {
					good, all := e.linear.Blocks()
					if good != a.eligible || all != 8 || e.linear != eng["linear"].linear || e.views != eng["look40"].views ||
						&e.c[0] != &eng["look40"].c[0] || e.left != eng["look40"].left+int64(a.mask) || e.scratch != 0 {
						t.Fatal(s, name, a, good, all)
					}
				}
				e.verify(x)
			}
			for _, name := range []string{"linear", "look30", "splitlookup", "copylinear"} {
				eng[name].pack()
				for _, other := range []string{"look40", "linear", "copylinear", "splitlookup"} {
					eng[other].verify(x)
				}
			}
		}
	}
}
