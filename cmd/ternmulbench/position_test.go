//go:build darwin || linux

package main

import (
	"fmatrix/internal/single"
	"testing"
)

func TestPositions(t *testing.T) {
	defer single.Start()()
	for _, q := range positionCases() {
		x := makeInput(q, 2026122807)
		for _, flip := range []bool{false, true} {
			g := positions(x, flip)
			if q.band == "swap" && len(g) != 9 || q.band == "stride" && len(g) != 18 {
				t.Fatal(q, len(g))
			}
			a, b := g[0], g[len(g)-1]
			if a.name == b.name || b.name != "alias" || &a.c[0] != &b.c[0] || a.plan != b.plan || a.work != b.work || a.output != b.output {
				t.Fatal("alias")
			}
			for _, e := range g {
				if e.fixed().Cap != 1 || e.left != int64(q.m*q.k/4) || e.scratch != int64(8*q.m) {
					t.Fatal(q, e.name)
				}
				e.verify(x)
				// Use the same steady-state window as the other engines.
				// AllocsPerRun samples process-wide counters, so one sample
				// alone can attribute an unrelated allocation to this batch.
				if got := testing.AllocsPerRun(6, func() { e.batch(1) }); got != 0 {
					t.Fatal(q, e.name, got)
				}
			}
		}
	}
}
