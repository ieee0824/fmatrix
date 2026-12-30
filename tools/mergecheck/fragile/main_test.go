package main

import (
	"bytes"
	"encoding/csv"
	"io"
	"slices"
	"strconv"
	"testing"
)

// Independent scalar counting evaluated every expression, including
// known zeroes, and inspected its two arguments before each sum.
func TestFragileCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf, "8", "both", 4723); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 1+4*(3+2*len(policies)) {
		t.Fatal(len(rows), err)
	}
	expected := [4][6]int64{
		{1645812, 3405132, 1084, 32840, 84920, 14552},
		{-3461940, 4090692, 1084, 46118, 112510, 10490},
		{2072736, 3595536, 906, 30120, 75984, 12848},
		{-3441312, 4261432, 906, 39897, 95385, 9505},
	}
	var seen [4]int
	for _, row := range rows[1:] {
		field := func(name string) string {
			i := slices.Index(rows[0], name)
			if i < 0 {
				t.Fatal(name)
			}
			return row[i]
		}
		number := func(name string) int64 {
			v, err := strconv.ParseInt(field(name), 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		i := 0
		if field("family") == "pooled" {
			i = 2
		}
		if field("case") == "flipped" {
			i++
		}
		want := expected[i]
		if number("verified_cells") != 4096 || number("sum") != want[0] || number("abs_sum") != want[1] ||
			number("operations") != number("products")+number("adds")+number("negations") {
			t.Fatal(row)
		}
		switch field("method") {
		case "primitive":
			if number("operations") != [4]int64{8192, 38656, 8192, 38656}[i] {
				t.Fatal(row)
			}
		case "majority":
			if number("operations") != [4]int64{8192, 28004, 8192, 25806}[i] {
				t.Fatal(row)
			}
		}
		if field("direction") == "AB" && field("method") == "deferred" {
			seen[i]++
			if number("plan_pairs") != want[2] || number("adds") != want[3] ||
				number("edges") != want[4] || number("cancelled") != want[5] {
				t.Fatal(row)
			}
		}
	}
	if seen != [4]int{1, 1, 1, 1} {
		t.Fatal(seen)
	}
}

func TestFragileTables(t *testing.T) {
	for _, pooled := range []bool{false, true} {
		x, err := generate(16, pooled, 917)
		if err != nil {
			t.Fatal(err)
		}
		for _, flip := range []bool{false, true} {
			b, changed := x.b, 0
			if flip {
				b, changed = x.flip(), 2*x.r/x.k
			}
			want := dense(x.a, b, x.n)
			if err := x.verify(want, flip); err != nil {
				t.Fatal(err)
			}
			for _, center := range []bool{false, true} {
				out, s, err := tableProduct(x.a, b, x.n, x.r, center)
				if err != nil || !slices.Equal(out, want) {
					t.Fatal(pooled, flip, center, err)
				}
				r, n := x.r, x.n
				nonzero := n + changed*(n-r)
				residual, offsets := nonzero, 0
				if center {
					residual, offsets = n, changed
				}
				if s.dots != uint64(r*n) || s.nonzeros != uint64(nonzero) ||
					s.residual != uint64(residual) || s.offsets != uint64(offsets) ||
					s.divisions != 2*uint64(n*n) {
					t.Fatal(pooled, flip, center, s)
				}
			}
		}
	}
}

func TestFragileDomain(t *testing.T) {
	for _, s := range []string{"", "4", "12", "64", "8,257"} {
		if run(io.Discard, s, "both", 1) == nil {
			t.Fatal(s)
		}
	}
	if run(io.Discard, "8", "other", 1) == nil ||
		run(io.Discard, "8", "both", 0) == nil ||
		run(io.Discard, "8", "both", 1<<32) == nil {
		t.Fatal("accepted invalid parameters")
	}
}
