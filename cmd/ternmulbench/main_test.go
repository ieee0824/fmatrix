//go:build darwin || linux

package main

import (
	"fmatrix/internal/single"
	"testing"
)

func TestSchedules(t *testing.T) {
	for set, count := range map[string]int{"check": 648, "pilot": 66, "confirm": 103} {
		seen := map[string]bool{}
		for _, q := range cases(set) {
			if seen[q.id()] || q.m < 1 || q.k < 1 || q.n < 1 || q.k > 131071 {
				t.Fatal(set, q)
			}
			seen[q.id()] = true
		}
		if len(seen) != count {
			t.Fatal(set, len(seen))
		}
	}
}
func TestControls(t *testing.T) {
	defer single.Start()()
	for _, q := range []shape{{"short", 7, 128, 1}, {"short", 9, 129, 2}, {"edge", 8, 96, 3}, {"tail", 17, 255, 4}, {"strided", 31, 256, 5}} {
		x := makeInput(q, 172)
		for _, name := range methods(q, single.BLASSequence != nil) {
			e := build(x, name)
			e.verify(x)
			e.pack()
			e.verify(x)
			if e.left < 1 || e.scratch < 0 {
				t.Fatal(q, name)
			}
			if name != "blas" {
				if n := testing.AllocsPerRun(6, func() { e.batch(1) }); n != 0 {
					t.Fatal(q, name, n)
				}
			}
		}
	}
}
