package tworangecheck

import (
	"math/bits"
	"testing"

	"fmatrix/rowspan"
)

func checkImplementation(t *testing.T, width, step int, mask uint64, bytesFirst bool, want, wantOld key) {
	objective := rowspan.Loops
	if bytesFirst {
		objective = rowspan.Bytes
	}
	var scan rowspan.TwoScan
	if err := scan.Start(width, step, objective); err != nil {
		t.Fatal(err)
	}
	var indices [64]int
	var runs [32]rowspan.Run
	countRuns := 0
	n := 0
	for rem := mask; rem != 0; {
		first := bits.TrailingZeros64(rem)
		end := first + bits.TrailingZeros64(^(rem >> first))
		runs[countRuns] = rowspan.Run{Start: first, End: end}
		countRuns++
		for j := first; j < end; j++ {
			indices[n] = j
			n++
		}
		if err := scan.AddRun(first, end); err != nil {
			t.Fatal(err)
		}
		rem &^= span(first, end)
	}
	r, err := scan.Finish()
	if err != nil {
		t.Fatal(err)
	}
	q, err := rowspan.SelectTwo(width, step, indices[:n], objective)
	if err != nil {
		t.Fatal(err)
	}
	if shortcut, ok := rowspan.Separated(width, step, runs[:countRuns], objective); ok && shortcut != q {
		t.Fatalf("width=%d step=%d mask=%#x bytesFirst=%t shortcut=%+v scan=%+v", width, step, mask, bytesFirst, shortcut, q)
	}
	words := [2]uint32{uint32(mask), uint32(mask >> 32)}
	fromBits, err := rowspan.SelectMask(width, step, words[:(width+31)/32], objective)
	if err != nil || fromBits != q {
		t.Fatalf("width=%d step=%d mask=%#x bytesFirst=%t filtered=%+v scan=%+v error=%v", width, step, mask, bytesFirst, fromBits, q, err)
	}
	one, err := rowspan.SelectOneMask(width, step, words[:(width+31)/32], objective)
	old, e := rowspan.Select(width, step, indices[:n], objective)
	short := key{one.Cost, one.Payload, 0, one.Length, one.Start, one.Length, 0, one.Exceptions}
	if one.Length > 0 {
		short[2] = 1
	}
	if bytesFirst {
		short[0], short[1] = short[1], short[0]
	}
	if err != nil || e != nil || one != old || short != wantOld {
		t.Fatalf("width=%d step=%d mask=%#x bytesFirst=%t one=%+v old=%+v", width, step, mask, bytesFirst, one, old)
	}
	if v, ok := rowspan.SeparatedOne(width, step, runs[:countRuns], objective); ok && v != old {
		t.Fatalf("width=%d step=%d mask=%#x bytesFirst=%t one shortcut=%+v old=%+v", width, step, mask, bytesFirst, v, old)
	}
	count := 0
	if q.Length != 0 {
		count++
	}
	if q.Length2 != 0 {
		count++
	}
	got := key{q.Cost, q.Payload, count, q.Length + q.Length2, q.Start, q.Length, q.Second, q.Exceptions}
	if bytesFirst {
		got[0], got[1] = got[1], got[0]
	}
	if got != want || r != q {
		t.Fatalf("width=%d step=%d mask=%#x bytesFirst=%t got=%v runs=%+v want=%v", width, step, mask, bytesFirst, got, r, want)
	}
}
