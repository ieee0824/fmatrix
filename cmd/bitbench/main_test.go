package main

import (
	"fmatrix/internal/single"
	"slices"
	"testing"
)

func TestAllRights(t *testing.T) {
	defer single.Start()()
	for _, spec := range []string{"16x131x1", "24x128x3", "8x1024x5", "32x64x17"} {
		for _, width := range []int{2, 4, 8} {
			names := []string{"prefix", "bytes"}
			if width == 4 {
				names = append(names, "tile", "tilebytes", "tile-fresh", "tilebytes-fresh")
			}
			if spec == "16x131x1" {
				names = append(names, "fresh")
			}
			if controls != nil && width == 4 {
				names = append(names, "serial", "shift", "scaled", "expand", "tilescaled", "tilescaled-fresh")
				if spec == "16x131x1" {
					names = append(names, "tail")
				}
			}
			if single.BLASBatch != nil {
				names = append(names, "blas", "sgemm")
				for _, layout := range layouts {
					names = append(names, layout.name)
				}
			}
			p := makeTrial(spec, width, 8, 3, names, 7)
			p.setup()
			if len(p.methods) != len(names) {
				t.Fatal(names)
			}
			for _, f := range p.methods {
				if f.Batch != nil {
					continue
				}
				clear(p.c)
				f.Run()
				if !slices.Equal(p.c, p.result(p.count-1)) {
					t.Fatal(f.Name)
				}
				if testing.AllocsPerRun(3, f.Run) != 0 {
					t.Fatal("allocation", f.Name)
				}
			}
		}
	}
}

func TestEverySignedByte(t *testing.T) {
	p := makeTrial("512x128x1", 8, 8, 1, []string{"bytes"}, 152)
	var seen [256]bool
	for _, v := range p.a {
		seen[uint8(v)] = true
	}
	if slices.Contains(seen[:], false) {
		t.Fatal("not all signed bytes are generated")
	}
}

func TestRejectPotentialFPRounding(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("benchmark accepts a possibly rounded FP32 reference")
		}
	}()
	makeTrial("8x1025x1", 8, 8, 1, []string{"blas"}, 1)
}

func TestBothSides(t *testing.T) {
	for _, n := range []string{"1", "2", "3", "8", "9"} {
		p := makeTrial("24x259x"+n, 4, 4, 3, []string{"prefix", "right8", "bytes"}, 17)
		p.setup()
		for _, f := range p.methods {
			clear(p.c)
			f.Run()
			if !slices.Equal(p.c, p.result(p.count-1)) {
				t.Fatal(f.Name)
			}
		}
	}
}
