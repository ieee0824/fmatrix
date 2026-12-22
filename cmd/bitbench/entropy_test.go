package main

import (
	"slices"
	"testing"
)

func TestEntropyFixtures(t *testing.T) {
	names := []string{"ans4", "ans8", "ans4all", "ans8all", "ans4strip", "ans8strip", "prefix", "bytes", "idx", "idx4", "idx5", "idx6", "idx7", "idxall", "idxstrip"}
	if goDecode != nil {
		names = append(names, "ans4go", "ans8go", "ans4wide", "ans8wide", "ans4sixteen", "ans8sixteen", "idxgo", "idxword", "idxearly", "idxlocalgo", "idxsharedgo")
	}
	var right []int8
	names = append(names, "idxrows", "idxlocal", "idxlocal4", "idxlocal5", "idxlocal6", "idxlocal7", "idxshared", "idxshared4", "idxshared5", "idxshared6", "idxshared7")
	var same *trial
	for _, name := range []string{"uniform", "bell", "narrow", "coupled", "adjacent"} {
		p := inputTrial("64x128x3", 4, 8, 2, names, 671, name)
		if right != nil && !slices.Equal(p.b, right) {
			t.Fatal("different right inputs")
		}
		right = p.b
		h := p.profile()
		if h.single <= 0 || h.single > 4 || h.mutual < -1e-12 || h.pair > 2*h.single+1e-12 {
			t.Fatal(h)
		}
		if name == "coupled" {
			if h.mutual < 1.5 {
				t.Fatal("too little correlation")
			}
			same = p
		}
		if name == "adjacent" {
			if h.mutual > 0.1 || same.profile().single != h.single {
				t.Fatal("pair permutation")
			}
			for i := 0; i < p.m; i += 8 {
				for j := range 8 {
					original := i + (j%2)*4 + j/2
					for k := range p.k {
						if p.a[(i+j)*p.k+k] != same.a[original*p.k+k] {
							t.Fatal("incorrect permutation")
						}
					}
				}
			}
		}
		p.setup()
		for _, m := range p.methods {
			if testing.AllocsPerRun(2, m.Run) != 0 {
				t.Fatal("allocation", name, m.Name)
			}
			if !slices.Equal(p.c, p.result(1)) {
				t.Fatal(name, m.Name)
			}
		}
	}
}
