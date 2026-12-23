package main

import (
	"bytes"
	"testing"

	"fmatrix/corner"
	"fmatrix/tools/armprobe/wire"
)

func TestUnsupportedPointControls(t *testing.T) {
	for _, p := range controls() {
		x := encode(new(bytes.Buffer), p)
		if x.Oracle != "ikj" {
			t.Fatal(x)
		}
		if p.m != 127 {
			continue
		}
		for side, data := range [][]int32{p.x, p.y} {
			a := must(corner.Pack(data, p.m, p.n))
			seen := make([]bool, p.m)
			count := 0
			for _, e := range a.Entries(nil) {
				if e.Value&1 == 0 {
					continue
				}
				r, c := int(e.Row), int(e.Col)
				if side == 1 {
					c = (p.n - c) % p.n
				}
				if seen[r] || r != c {
					t.Fatal(x, e)
				}
				seen[r] = true
				count++
			}
			if count != p.m {
				t.Fatal(x, count)
			}
		}
		point := false
		for _, id := range x.Methods {
			if id == wire.Point {
				point = true
			}
		}
		if point != (x.ZA == p.m) || x.ZA != x.ZB {
			t.Fatal(x)
		}
	}
}
