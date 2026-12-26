package main

import (
	"math/big"
	"slices"
	"testing"

	"fmatrix/internal/indexpanel"
)

// Rerun the bound from the full histogram. Use integers for the strict
// inequalities at the first unsupported size and the covering calculation.
func checkRelabelBound(t *testing.T, h histogram) {
	t.Helper()
	num := new(big.Int)
	for b, entry := range h {
		for n, list := range entry.core {
			if n <= b {
				continue
			}
			for f, count := range list[:b+2] {
				if count > 0 {
					num.Add(num, mul(number(count), tail(n, b, 1, f)))
				}
			}
		}
	}
	q := choose(columns, degree)
	if num.String() != "43544754375727" || q.String() != "93343021201262177400" {
		t.Fatal(num, q)
	}
	if mul(num, big.NewInt(2143611)).Cmp(q) >= 0 || mul(num, big.NewInt(2143612)).Cmp(q) < 0 {
		t.Fatal("strict threshold")
	}
	if mul(num, big.NewInt(1<<24)).Cmp(mul(q, big.NewInt(8))) >= 0 {
		t.Fatal("full row range")
	}
	// The sum of the tail probabilities also bounds the total number
	// of exceptions, rather than just the number of affected rows.
	total := new(big.Int).Set(num)
	for gap := 2; gap <= 5; gap++ {
		for b, entry := range h {
			if b+gap > degree {
				continue
			}
			for n, list := range entry.core {
				if n < b+gap {
					continue
				}
				for f, count := range list[:b+gap+1] {
					if count > 0 {
						total.Add(total, mul(number(count), tail(n, b, gap, f)))
					}
				}
			}
		}
	}
	if total.String() != "43830429609448" || mul(total, big.NewInt(1<<24)).Cmp(mul(q, big.NewInt(8))) >= 0 {
		t.Fatal("total spill bound", total)
	}
	square, den2 := mul(num, num), mul(q, q)
	if mul(square, square).Cmp(mul(den2, q)) >= 0 {
		t.Fatal("four relabelings")
	}
	t.Log("upper numerator", num, "denominator", q, "last support count below one", 2143611)
}

// All worst 16-column rows from the fixed map share the SAME relabeling.
// Verify both compressed products against fresh direct sums for every row.
func checkWorstRelabel(t *testing.T, cases map[set]bool) {
	t.Helper()
	cols := make([]byte, 0, degree*len(cases))
	for row := range cases {
		for row.size() > 0 {
			cols = append(cols, byte(row.pop()))
		}
	}
	label := make([]byte, columns)
	for j := range label {
		label[j] = byte((73*j + 41) % 128)
	}
	base, err := indexpanel.PackMatched(cols, len(cases), columns, degree, indexpanel.MatchSingle)
	if err != nil || base.Spills() != 5*len(cases) {
		t.Fatal("original exceptions", err)
	}
	changed, err := indexpanel.PackRelabeled(cols, len(cases), columns, degree, indexpanel.MatchSingle, label)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Spills() != 0 || base.Bytes()-changed.Bytes() != 20*len(cases) {
		t.Fatal("remaining exceptions", changed.Spills())
	}
	t.Log("rows", len(cases), "spills", base.Spills(), changed.Spills(), "bytes", base.Bytes(), changed.Bytes())
	for pass := range 4 {
		b := make([]int8, 4*columns)
		for i := range b {
			b[i] = int8((i*i+127*i+17*pass)*(2*pass+1) + i/9)
		}
		want := make([]int32, 4*len(cases))
		for i, j := range cols {
			for lane := range 4 {
				want[4*(i/degree)+lane] += int32(b[4*int(j)+lane])
			}
		}
		for _, p := range []*indexpanel.Matched{base, changed} {
			dst, w := make([]int32, len(want)), make([]uint32, p.WorkLen4())
			if err := p.Mul4(dst, b, w); err != nil || !slices.Equal(dst, want) {
				t.Fatal("bad relabeled product", pass, err)
			}
		}
	}
}
