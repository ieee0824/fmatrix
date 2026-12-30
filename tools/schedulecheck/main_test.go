package main

import (
	"bytes"
	"encoding/csv"
	"io"
	"slices"
	"strings"
	"testing"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func TestActualPermutations(t *testing.T) {
	const roster = "case,group,m,k,n,method\nx,a,3,2,1,left\nx,a,3,2,1,right\nz,b,4,3,4,left\nz,b,4,3,4,right\n"
	r := load(strings.NewReader(roster), "product", false)
	defer single.Start()()
	var out bytes.Buffer
	methods := func() []single.Method {
		return []single.Method{{Name: "left", Run: func() {}, Cap: 1}, {Name: "right", Run: func() {}, Cap: 1}}
	}
	benchpair.RunMatched(&out, io.Discard, io.Discard, []benchpair.Job{
		{Name: "x", Group: "a", M: 3, K: 2, N: 1, Methods: methods},
		{Name: "z", Group: "b", M: 4, K: 3, N: 4, Methods: methods},
	}, 1821, true, "left")
	if err := replay(bytes.NewReader(out.Bytes()), r, "product", 1821, 2); err != nil {
		t.Fatal(err)
	}
	if replay(bytes.NewReader(out.Bytes()), r, "product", 1822, 2) == nil {
		t.Fatal("accepted wrong seed")
	}
	rows, e := csv.NewReader(&out).ReadAll()
	if e != nil || len(rows) != 25 {
		t.Fatal(e)
	}
	// Remain a valid reversed pair and a permutation of all methods,
	// but inconsistent with the original random seed.
	for _, ij := range [][2]int{{1, 2}, {6, 5}} {
		a, b := rows[ij[0]], rows[ij[1]]
		a[4], b[4] = b[4], a[4]
	}
	if err := csv.NewWriter(&out).WriteAll(rows); err != nil {
		t.Fatal(err)
	}
	if replay(&out, r, "product", 1821, 2) == nil {
		t.Fatal("accepted modified order")
	}
}

func TestCounts(t *testing.T) {
	const data = "case,group,m,k,method\nx,x,2,2,dense\nx,x,2,2,y\n"
	p := load(strings.NewReader(data), "product", true)
	q := load(strings.NewReader(data), "setup", true)
	if len(p) != 2 || p[0].n != "1" || p[1].n != "4" || !slices.Equal(p[0].methods, []string{"dense", "y", "blas", "duplicate"}) ||
		len(q) != 1 || q[0].n != "0" || !slices.Equal(q[0].methods, p[0].methods[1:]) {
		t.Fatal(p, q)
	}
}
