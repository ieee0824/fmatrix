package main

import (
	"fmt"

	"fmatrix/corner"
)

// Several rows are essential: the first has no preceding output and
// intentionally takes a distinct path. Include odd widths and a final
// residue which aliases the upper half of the last output word.
func liftEdges() []pair {
	var out []pair
	for _, tc := range []struct {
		name        string
		k           int
		left, right []int64
	}{
		{"positive", 1, []int64{65535, 65535, 65535}, []int64{65535, 65535, 65535}},
		{"negative", 1, []int64{-65535, -65535, -65535}, []int64{65535, 65535, 65535}},
		{"at-shift", 1, []int64{1 << 30, 1 << 29, 1}, []int64{1, -1, 1}},
		{"over-shift", 1, []int64{1 << 31, 1, 2}, []int64{-1, 1, 1}},
		{"time-power", 1 << 30, []int64{1, -1, 1}, []int64{-1, -1, 1}},
		{"whole", 5, []int64{255, -255, 255}, []int64{-255, 255, 255}},
		{"short", 1, []int64{65535, 65535, 65535}, []int64{-1}},
		{"shift-both", 1, []int64{1 << 29, 1 << 28, 1}, []int64{-2, 2, 1}},
		{"carry", 7, []int64{20001, -30001, 20001}, []int64{10001, 10001, 10001}},
	} {
		p := pair{name: "lift-" + tc.name, m: len(tc.left), k: tc.k, n: len(tc.right)}
		for i, x := range tc.left {
			p.e = append(p.e, corner.Entry{Row: int32(i), Col: 0, Value: x})
		}
		for j, y := range tc.right {
			p.f = append(p.f, corner.Entry{Row: 0, Col: int32(j), Value: y})
		}
		out = append(out, p)
	}
	for i := range 16 {
		p := grid(2+i, 1+2*i, []int{3, 31}[i%2], 1<<(i%6), i%4 < 2, i%3 == 0, 0)
		p.name = fmt.Sprintf("lift-strip-%02d", i)
		out = append(out, p)
	}
	return out
}
