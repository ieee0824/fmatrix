package main

import (
	"bytes"
	"encoding/csv"
	"slices"
	"testing"

	"fmatrix/internal/matrixcases"
)

func TestTiny(t *testing.T) {
	for _, no := range []bool{false, true} {
		r := exactCount{m: 4, n: 3, base: 2, no: no}
		r.run()
		want := 267
		if no {
			want = 279
		}
		if len(r.trees) != 16 || len(r.groups) != 15 || r.matrices != 330 || r.edgeExact != 132 ||
			r.linksExact != want || r.linkGains != 198 || r.combined < r.groupExact {
			t.Fatalf("unexpected sign setting %t totals %d %d %d %d", no, r.matrices, r.edgeExact, r.linksExact, r.linkGains)
		}
	}
}
func TestCanonical(t *testing.T) {
	a := []int{3, 3, 1, 0, 2, 0}
	b := canonical(a, 4)
	if !slices.Equal(b, []int{0, 0, 1, 2, 3, 2}) {
		t.Fatal(b)
	}
	if x, y, z := overlap(6, a, b); x != 2 || y != x || z != x {
		t.Fatal(x, y, z)
	}
	if x, y, z := overlap(6, b, nil); x != 2 || y != 15 || z != 2 {
		t.Fatal(x, y, z)
	}
}
func TestHidden(t *testing.T) {
	var b bytes.Buffer
	out := newWriter(&b)
	for _, seed := range []uint64{53101, 53203} {
		a := matrixcases.WalkSeries(32, 32, 4, 0, true, seed, 10001)
		blind(out, a, 4, 0, 10001, seed)
	}
	out.flush()
	rows, err := csv.NewReader(&b).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatal(err)
	}
	for _, r := range rows {
		if len(r) != 17 || r[5] != "true" || r[6] != "4" || r[10] != "true" || r[12] != r[13] {
			t.Fatal(r)
		}
	}
}
func TestPartitionTable(t *testing.T) {
	var b bytes.Buffer
	w := newWriter(&b)
	matrices(w, matrixcases.Orbit(), "branch-m64-k64-g4-e3")
	rr, e := csv.NewReader(&b).ReadAll()
	if e != nil || len(rr) != 2 || len(rr[0]) != 32 || rr[1][9] != "true" || rr[1][31] != "2240" {
		t.Fatal(rr, e)
	}
}
