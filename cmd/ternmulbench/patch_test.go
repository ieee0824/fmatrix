//go:build darwin || linux

package main

import (
	"slices"
	"testing"
)

func TestPatchInputs(t *testing.T) {
	var before []int8
	for _, band := range patchBands {
		x := makeInput(shape{band, 40, 512, 1}, patchSeed)
		y := makeInput(shape{band, 40, 512, 2}, patchSeed)
		if !slices.Equal(x.a, y.a) {
			t.Fatal(band)
		}
		if before != nil && band != "ptwo" {
			for i, a := range before {
				if band == "pfour" || band == "pmix" {
					if (a == 0) != (x.a[i] == 0) || (a != x.a[i] && i/512%10/2 != 2) {
						t.Fatal(band, i)
					}
				} else if a != 0 && a != x.a[i] {
					t.Fatal(band, "not nested", i)
				}
			}
		}
		before = x.a
		group := map[string]*engine{}
		for _, name := range methods(x.shape, false) {
			e := scheduledEngine(x, name, group)
			group[name] = e
			e.verify(x)
			e.pack()
			e.verify(x)
		}
		if len(group) != 18 {
			t.Fatal("method roster")
		}
		for _, name := range []string{"fastrepair", "delayed", "pairfix", "copypairfix"} {
			if group[name].left != group["repair"].left || group[name].scratch != 0 {
				t.Fatal(name)
			}
		}
	}
}
