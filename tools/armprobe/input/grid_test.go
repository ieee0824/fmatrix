package main

import (
	"bytes"
	"slices"
	"testing"

	"fmatrix/corner"
	"fmatrix/internal/intproduct"
)

func TestGridOracle(t *testing.T) {
	for _, h := range []bool{true, false} {
		for _, off := range []int{0, 1, 2, 4} {
			p := grid(7, 3, 31, 4, true, h, off)
			got, want := make([]int64, p.m*p.n), make([]int64, p.m*p.n)
			x := expand(must(corner.New(p.m, p.k, p.e)))
			y := expand(must(corner.New(p.k, p.n, p.f)))
			p.closed(got)
			intproduct.Triple(want, x, y, p.m, p.k, p.n)
			if !slices.Equal(got, want) {
				t.Fatal(h, off, got, want)
			}
			meta := encode(new(bytes.Buffer), p)
			if meta.Factor != map[int]int{0: 2, 1: 0, 2: 1, 4: 2}[off] {
				t.Fatal(meta)
			}
		}
	}
}

func TestGridStretch(t *testing.T) {
	short := grid(19, 11, 3, 1, true, false, 0)
	long := grid(19, 11, 3, 1024, true, false, 0)
	x, y := make([]int64, 19*11), make([]int64, 19*11)
	short.closed(x)
	long.closed(y)
	for i, v := range x {
		if y[i] != v*1024 {
			t.Fatal(i, v, y[i])
		}
	}
	a, b := encode(new(bytes.Buffer), short), encode(new(bytes.Buffer), long)
	if a.P != b.P || a.Rank != b.Rank || a.V != b.V || a.Factor != 0 || b.Factor != 10 || b.Shear != 5 {
		t.Fatal(a, b)
	}
}

func TestScaleEdges(t *testing.T) {
	for _, p := range scaleEdges() {
		meta := encode(new(bytes.Buffer), p)
		if meta.Packed != 1 || meta.Bits == 0 {
			t.Fatal(meta)
		}
	}
}
