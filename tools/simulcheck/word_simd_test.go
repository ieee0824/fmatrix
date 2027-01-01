//go:build goexperiment.simd

package main

import (
	"testing"

	"fmatrix/internal/single"
)

func TestWordMethods(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	if len(wordJobs()) != 6 {
		t.Fatal("word case count")
	}
	for _, c := range []rectCase{
		{"tiny", 1, 1, 1, 11}, {"odd", 37, 224, 135, 576}, {"tall", 77, 225, 1, 12}, {"deep", 3, 1024, 109, 13},
		{"last", 2, 2047, 113, 14},
	} {
		methods := makeWordMethods(drawRows(c))
		if len(methods) != 6 {
			t.Fatal(c)
		}
		for i, m := range methods {
			if m.Name != []string{"dense", "cols", "unit", "full", "guarded", "staged"}[i] || (m.Batch != nil) != (i == 0) {
				t.Fatal(c, m.Name)
			}
			if testing.AllocsPerRun(2, m.Run) != 0 {
				t.Fatal(c, m.Name)
			}
		}
	}
}
