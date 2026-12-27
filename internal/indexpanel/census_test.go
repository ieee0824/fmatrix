//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && censusprobe)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/coindex"
)

func censusReference(rows []byte, n int) coindex.TripleCosts {
	var c coindex.TripleCosts
	support := func(a, b, d int) uint16 {
		seen := map[[3]byte]bool{}
		for r := rows; len(r) > 0; r = r[n:] {
			seen[[3]byte{r[a], r[b], r[d]}] = true
			if len(seen) > 256 {
				return 257
			}
		}
		return uint16(len(seen))
	}
	for i := range n {
		c.Single[i] = support(i, i, i)
		for j := i + 1; j < n; j++ {
			*c.Pair(i, j) = support(i, j, j)
			for k := j + 1; k < n; k++ {
				*c.Triple(i, j, k) = support(i, j, k)
			}
		}
	}
	return c
}

func checkCensus(t *testing.T, rows []byte, n int) {
	t.Helper()
	var s trioSet
	want := censusReference(rows, n)
	original := slices.Clone(rows)
	for mode := CensusRules; mode <= CensusUnique; mode++ {
		var got coindex.TripleCosts
		s.census(rows, n, mode, &got)
		if !slices.Equal(rows, original) {
			t.Fatalf("packed input changed n=%d mode=%d", n, mode)
		}
		if want != got {
			for i := range n {
				if got.Single[i] != want.Single[i] {
					t.Fatalf("n=%d mode=%d singles[%d]", n, mode, i)
				}
				for j := i + 1; j < n; j++ {
					if *got.Pair(i, j) != *want.Pair(i, j) {
						t.Fatalf("n=%d mode=%d pair[%d,%d]", n, mode, i, j)
					}
					for k := j + 1; k < n; k++ {
						actual, expected := *got.Triple(i, j, k), *want.Triple(i, j, k)
						if actual != expected {
							t.Fatalf("n=%d mode=%d triple[%d,%d,%d]=%d want %d", n, mode, i, j, k, actual, expected)
						}
					}
				}
			}
			t.Fatal("out-of-range costs changed")
		}
	}
}

func TestCensusAllWidths(t *testing.T) {
	r := rand.New(rand.NewPCG(261228, 251))
	for n := 1; n <= 16; n++ {
		for _, q := range []int{1, 3, 9, 16, 17, 256} {
			m := []int{1, 11, 257, 511, 512, 513, 771}[r.IntN(7)]
			var rows []byte
			for i := 0; i < m; i++ {
				for j := 0; j < n; j++ {
					v := r.IntN(q)
					if j%4 == 1 {
						v = i % q
					}
					if j%4 == 3 {
						v = i % min(q, 8)
					}
					rows = append(rows, byte(255-17*j-v*51))
				}
			}
			checkCensus(t, rows, n)
		}
	}
}

func TestCensusThresholds(t *testing.T) {
	for _, unique := range []int{255, 256, 257, 511, 512, 513} {
		var rows []byte
		for i := range 1301 {
			z := i % unique
			// Every 16-by-16 pair appears by row 256. Alternative rows
			// lifting the third symbol may first arrive after row 512.
			if i <= 511 {
				z %= 256
			}
			rows = append(rows, byte(z%16+240), byte(z/16%16), byte(z/256), byte(z/16%16), byte(z%13))
		}
		checkCensus(t, rows, 5)
	}
	// Wide alphabet, including rank 255, duplicates and a functional dependency.
	for _, m := range []int{256, 257, 512, 513, 1300} {
		var rows []byte
		for i := range m {
			rows = append(rows, byte(i), byte(i*73), byte(i/256), byte(i/19), byte(i/3))
		}
		checkCensus(t, rows, 5)
	}
}

func TestCensusPlans(t *testing.T) {
	r := rand.New(rand.NewPCG(321, 987))
	for _, n := range []int{1, 2, 3, 6, 7, 8, 10, 15, 16} {
		for _, q := range []int{4, 16, 63} {
			m := 521
			k := 8 * n
			a := make([]int8, m*k)
			for i := 0; i < m; i++ {
				for j := 0; j < n; j++ {
					x := r.IntN(q)
					if j%3 == 1 {
						x = i % q
					}
					if j%3 == 2 {
						x = i * 13 % q
					}
					for b := 0; b < 8; b++ {
						a[i*k+8*j+b] = int8((x >> b) & 1)
					}
				}
			}
			old := slices.Clone(a)
			base, err := PackTrios(a, m, k, TrioOps)
			if err != nil {
				t.Fatal(err)
			}
			for mode := CensusHash; mode <= CensusUnique; mode++ {
				p, err := PackCensus(a, m, k, mode)
				if err != nil || p.m != m || p.k != k || !slices.Equal(a, old) ||
					!slices.Equal(p.data, base.data) || p.WorkLen4() != base.WorkLen4() {
					t.Fatal(n, q, mode, err)
				}
				if mode == CensusGate {
					checkTrio(t, p, a)
				}
			}
		}
	}
	for _, k := range []int{0, 1, 7, 9, 127, 129, 136} {
		if _, err := PackCensus(make([]int8, k), 1, k, CensusGate); err != ErrShape {
			t.Fatal(k, err)
		}
	}
	a := make([]int8, 128)
	if _, err := PackCensus(a, 1, 128, CensusUnique+1); err != ErrShape {
		t.Fatal(err)
	}
	a[127] = -1
	if _, err := PackCensus(a, 1, 128, CensusFan); err != ErrShape {
		t.Fatal(err)
	}
}

func TestCensusNoHeap(t *testing.T) {
	var s trioSet
	for _, q := range []int{9, 35} {
		rows := make([]byte, 16*600)
		for i := range rows {
			rows[i] = byte(i % q)
		}
		for mode := CensusRules; mode <= CensusUnique; mode++ {
			if a := testing.AllocsPerRun(2, func() {
				var c coindex.TripleCosts
				s.census(rows, 16, mode, &c)
			}); a != 0 {
				t.Fatal(mode, q, a)
			}
		}
	}
}
