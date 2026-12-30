//go:build darwin || linux

package main

import (
	"fmatrix/internal/single"
	"testing"
)

func TestClassificationSchedule(t *testing.T) {
	defer single.Start()()
	for _, band := range routingBands {
		x := makeInput(shape{band, 90, 128, 1}, routingSeed)
		a := linearAssessment(x)
		impl := map[string]*engine{}
		for _, name := range classificationNames {
			e := scheduledEngine(x, name, impl)
			if impl[name] != nil {
				t.Fatal(name)
			}
			impl[name] = e
			e.verify(x)
			method := e.method("pack")
			method.Run()
			e.verify(x)
			add := a.mask
			if name == "pack" {
				add = 0
			}
			if e.left != int64(2*x.k*a.groups+add) || e.scratch != 0 || &e.c[0] != &impl["pack"].c[0] {
				t.Fatal(name, a, e.left)
			}
		}
		for i := range 2 {
			for _, name := range classificationNames {
				e := impl[name]
				e.pack()
				e.verify(x)
			}
			if i == 1 {
				break
			}
			for _, name := range []string{"scan", "nibble", "copynibble"} {
				if impl[name].views.lookup != impl["scalar"].views.lookup {
					t.Fatal("moved compressed input", name)
				}
			}
		}
	}
}
