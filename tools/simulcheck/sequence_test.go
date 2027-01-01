//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"testing"
)

func TestSequenceChecks(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range []rectCase{{"odd", 17, 42, 19, 3}, {"matched", 384, 176, 384, 553}, {"guard", 384, 272, 384, 13553}} {
		for _, m := range makeSequence(drawRows(c)) {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(m.Name)
			}
			if m.Batch != nil && testing.AllocsPerRun(1, func() { m.Batch(2) }) != 0 {
				t.Fatal(m.Name)
			}
		}
	}
}
