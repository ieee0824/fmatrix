package main

import (
	"testing"
	"unsafe"

	"fmatrix/orbit"
)

// Only this file uses the production package. The exhaustive oracles
// operate on raw coefficient matrices and integer storage categories.
func TestPackSpaceActualArrays(t *testing.T) {
	header := uint64(unsafe.Sizeof(struct {
		spans, ids, values []byte
		rows               bool
	}{}))
	check := func(a []int64, labels []int, g, bytes, streams, work int) {
		t.Helper()
		q, err := orbit.CompileUnits(a, len(a), 1, labels, g, orbit.UnitOptions{Search: orbit.Exact})
		if err != nil {
			t.Fatal(err)
		}
		got := q.Stats().PayloadBytes
		if got != uint64(bytes) || q.RetainedBytes() != uint64(unsafe.Sizeof(*q))+header*uint64(streams)+got ||
			q.WorkLen(4) != work {
			t.Fatalf("m=%d g=%d payload=%d retained=%d work=%d", len(a), g, got, q.RetainedBytes(), q.WorkLen(4))
		}
		x := []int64{-1 << 63, 1, 0, 1<<63 - 1}
		y := make([]int64, len(a)*4)
		if err := q.Mul(y, x, 4, make([]int64, work)); err != nil {
			t.Fatal(err)
		}
		for i, c := range a {
			for j, v := range x {
				if y[4*i+j] != int64(uint64(c)*uint64(v)) {
					t.Fatal("bad product", i, j)
				}
			}
		}
	}
	for _, tc := range []struct {
		m, id, word int
		v           int64
	}{
		{256, 1, 1, -128}, {257, 2, 2, 128}, {65536, 2, 4, 32768}, {65537, 4, 8, -2147483649},
	} {
		a := make([]int64, tc.m)
		a[0], a[tc.m-1] = 1, tc.v
		check(a, nil, 0, 16+2*tc.id+tc.word, 1, 4)
	}
	labels := []int{0, 0, 1, 1}
	check([]int64{0, 0, 0, 0}, labels, 2, 0, 0, 4)
	// Each duplicated value is a strict majority after appending
	// the virtual zero. Arithmetic chooses two biases. The raw column
	// instead costs 16 + 4*(1+1) = 24 bytes and needs no labels.
	check([]int64{17, 17, -2, -2}, labels, 2, 36, 1, 12)
	p := spaceInput{groups: [][][]int64{{{17}, {17}}, {{-2}, {-2}}}}
	if got := spaceCompare(t, p, spaceModel{}); got[0] != 24 {
		t.Fatal("storage optimum", got)
	}
	// Two nonempty streams, one group, no label array. Three equal
	// coefficients guarantee the bias 7. One +1 residual remains.
	check([]int64{7, 7, 7, 8}, nil, 1, 35, 2, 8)
}
