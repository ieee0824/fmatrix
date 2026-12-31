package main

import (
	"testing"

	"fmatrix/internal/single"
)

func TestCallPaths(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, pack := range []bool{false, true} {
		c := callCase{"odd", 13, 173, 19, pack}
		for _, m := range c.methods() {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(m.Name)
			}
			if m.Batch != nil && testing.AllocsPerRun(1, func() { m.Batch(3) }) != 0 {
				t.Fatal(m.Name)
			}
		}
	}
}
