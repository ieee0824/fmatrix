//go:build darwin || linux

package main

import (
	"slices"
	"testing"

	"fmatrix/internal/single"
)

func TestBursts(t *testing.T) {
	defer single.Start()()
	seen := map[string]bool{}
	for _, q := range bursts() {
		if seen[q.id()] || q.m != 240 || q.k%128 != 0 || q.uses < 1 {
			t.Fatal(q)
		}
		seen[q.id()] = true
	}
	if len(seen) != 70 {
		t.Fatal(len(seen))
	}
	for _, q := range []shape{{"burst", 240, 128, 2}, {"burst", 240, 128, 1}, {"burst", 240, 1024, 1}} {
		x := makeInput(q, 2026122807)
		a, b := slices.Clone(x.a), slices.Clone(x.b)
		es := burstEngines(x)
		if len(es) != 5 || es[0].pack != nil || es[1].pack != nil || &es[0].c[0] != &es[1].c[0] {
			t.Fatal("raw control")
		}
		for _, e := range es {
			for _, u := range []int{1, 2, 3, 4, 7, 15} {
				f := burstMethod(e, u)
				if (f.Cap > 0) != (e.pack != nil) {
					t.Fatal(e.name, "cap")
				}
				verifyBurst(x, e, f, u)
			}
			if !slices.Equal(a, x.a) || !slices.Equal(b, x.b) {
				t.Fatal(q, e.name, "mutated input")
			}
		}
	}
}

func TestBurstOrder(t *testing.T) {
	var seq []int
	e := &engine{name: "manual", pack: func() { seq = append(seq, -1) }, run: func(i int) { seq = append(seq, i) }}
	f := burstMethod(e, 7)
	seq = seq[:0]
	f.Run()
	f.Run()
	expected := []int{-1, 0, 1, 2, 3, 0, 1, 2, -1, 0, 1, 2, 3, 0, 1, 2}
	if !slices.Equal(expected, seq) {
		t.Fatal(seq)
	}
}
