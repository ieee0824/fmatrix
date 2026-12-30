package main

import (
	"encoding/csv"
	fg "fmatrix/factorgrid"
	"os"
	"slices"
	"strconv"
	"testing"
)

// The reference command never calls factorgrid. Only this test
// connects its counts to the public implementations.
func TestSweepCounts(t *testing.T) {
	file, err := os.Open("../../results/sweepcheck/counts.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil || len(rows) != 21 || !slices.Equal(rows[0], header) {
		t.Fatal(len(rows), err)
	}
	seen := make(map[shape]bool)
	total := int64(0)
	for _, line := range rows[1:] {
		value := func(name string) int {
			z, err := strconv.Atoi(line[slices.Index(header, name)])
			if err != nil {
				t.Fatal(line, err)
			}
			return z
		}
		s := shape{value("k"), value("r"), value("d")}
		if seen[s] || !slices.Equal(s.record(), line) {
			t.Fatal(s)
		}
		seen[s] = true
		m, p := value("m"), value("profiles")
		expected := value("total_new")
		if s.d > 0 {
			a, e := fg.CompileProfileCube(s.k, s.r, s.d)
			if e != nil || a.Profiles() != p || a.Order() != m || a.Stats().Additions != expected ||
				a.TransposeStats().Additions != expected+(p-1)*m {
				t.Fatal(s, e)
			}
			if s.k == 16 && s.r == 6 && s.d == 4 {
				t.Log("cube", a.Stats().Additions, a.TransposeStats().Additions, a.WorkLen(), a.RowWorkLen(), a.TransposeWorkLen())
			}
		} else {
			// For central layers the implementation inverts just half
			// of the rows. H_0 is the value at the complementary label.
			if s.k == 2*s.r {
				expected -= value("inverse")/2 + m/2
			}
			a, e := fg.CompileTernarySweep(s.k, s.r)
			if e != nil || a.Profiles() != p || a.Order() != m || a.Stats().Additions != expected {
				t.Fatal(s, e, expected)
			}
			t.Log("ternary", s, a.Stats().Additions, a.WorkLen())
		}
		total += int64(value("dense_cells"))
	}
	if total != 23724761 {
		t.Fatal(total)
	}
}
