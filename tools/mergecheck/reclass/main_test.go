package main

import (
	"bytes"
	"encoding/csv"
	"math/bits"
	"slices"
	"strings"
	"testing"
)

// Exhaust every row subset and every column pair. No class IDs, rank,
// distances or representative columns from the main checker are reused.
func enumerateKeep(a, b matrix) (int, int) {
	c, q := 0, 0
	var visit func(int, int)
	visit = func(lo, hi int) {
		mid := (lo + hi) / 2
		if hi-lo > 1 {
			visit(lo, mid)
			visit(mid, hi)
		}
		for j := range b.c {
			for k := range j {
				same := true
				for u := lo; u < hi; u++ {
					same = same && b.at(u, j) == b.at(u, k)
				}
				if same {
					continue
				}
				for mask := 0; mask < 1<<a.r; mask++ {
					equal, pair := true, true
					for i := range a.r {
						if mask>>i&1 == 0 {
							continue
						}
						var l, r int64
						for u := lo; u < hi; u++ {
							v := a.at(i, u) * (b.at(u, j) - b.at(u, k))
							if u < mid {
								l += v
							} else {
								r += v
							}
						}
						equal = equal && l+r == 0
						pair = pair && l == 0 && r == 0
					}
					if equal {
						c = max(c, 1+bits.OnesCount(uint(mask)))
					}
					if hi-lo > 1 && pair {
						q = max(q, 1+bits.OnesCount(uint(mask)))
					}
				}
			}
		}
	}
	visit(0, a.c)
	return c, q
}

func TestGramBoundary(t *testing.T) {
	for word := range 512 {
		a := makeMatrix(3, 3, func(i, j int) int64 { return int64(word >> (3*i + j) & 1) })
		b := makeMatrix(3, 2, func(k, j int) int64 {
			var v int64
			for i := range a.r {
				v += int64(k+1) * a.at(i, k) * int64(1+j*(i+1))
			}
			return v
		})
		for _, y := range []matrix{a.transpose(), b} {
			_, z := oracle(a, y, true)
			c, q := enumerateKeep(a, y)
			if z.merged != 0 || z.saved != 0 || z.keepC != c || z.keepQ != q {
				t.Fatal(word, y, z, c, q)
			}
		}
	}
}

// Remove physical rows and columns simultaneously without contracting
// the inner coordinate tree, and check the universal threshold for each
// pair of output dimensions. Include columns with duplicate restrictions.
func TestJointSelection(t *testing.T) {
	cases := witnesses()
	s := source(47)
	random := func(i, j int) int64 { return int64((s.next()>>24)%3) - 1 }
	for range 48 {
		cases = append(cases, problem{"joint", uint32(s), makeMatrix(3, 4, random), makeMatrix(4, 3, random)})
	}
	takeRows := func(x matrix, mask int) matrix {
		var rows []int
		for i := range x.r {
			if mask>>i&1 != 0 {
				rows = append(rows, i)
			}
		}
		return makeMatrix(len(rows), x.c, func(i, j int) int64 { return x.at(rows[i], j) })
	}
	for _, x := range cases {
		a, b := x.a, x.b
		_, f := oracle(a, b, true)
		_, g := oracle(b.transpose(), a.transpose(), true)
		type shape struct{ rows, cols int }
		loseC, loseQ := make(map[shape]bool), make(map[shape]bool)
		for i := 1; i < 1<<a.r; i++ {
			for j := 1; j < 1<<b.c; j++ {
				u, v := takeRows(a, i), takeRows(b.transpose(), j)
				_, left := oracle(u, v.transpose(), false)
				_, right := oracle(v, u.transpose(), false)
				key := shape{u.r, v.r}
				loseC[key] = loseC[key] || left.merged+right.merged != 0
				loseQ[key] = loseQ[key] || left.saved+right.saved != 0
			}
		}
		for rows := 1; rows <= a.r; rows++ {
			for cols := 1; cols <= b.c; cols++ {
				key := shape{rows, cols}
				bad := func(h, k int) bool {
					return (cols > 1 && rows < h) || (rows > 1 && cols < k)
				}
				if loseC[key] != bad(f.keepC, g.keepC) || loseQ[key] != bad(f.keepQ, g.keepQ) {
					t.Fatal(x, key, f, g, loseC[key], loseQ[key])
				}
			}
		}
	}
}

func TestDirectionAndOutputSelection(t *testing.T) {
	loss := map[string][4]int{
		"one-way": {0, 0, 2, 1}, "sibling": {1, 0, 1, 0},
		"physical": {}, "collision": {2, 1, 0, 0}, "oriented": {},
		"identity": {}, "dense-gram": {}, "weight4": {}, "weight5": {2, 1, 0, 0},
	}
	for _, x := range witnesses() {
		var counts [4]int
		a, b := x.a, x.b
		for dir := range 2 {
			want, err := dense(a, b)
			if err != nil {
				t.Fatal(err)
			}
			z, err := compare(a, b, want, true)
			if err != nil {
				t.Fatal(x.name, err)
			}
			c, q := enumerateKeep(a, b)
			if z.keepC != c || z.keepQ != q {
				t.Fatal(x.name, dir, c, q, z)
			}
			counts[2*dir], counts[2*dir+1] = z.merged, z.saved
			a, b = b.transpose(), a.transpose()
		}
		if counts != loss[x.name] {
			t.Fatal(x.name, counts)
		}
	}
}

func TestPublicAndStratified(t *testing.T) {
	cases := []struct {
		a, b                      matrix
		raw, full, selected, paid uint64
		rankB                     int
	}{
		{queen(), queen(), 46220, 46220, 29056, 50936, 64},
		{expense(8), strata(256, 73, false), 47118, 40206, 40206, 40206, 113},
		{expense(8), strata(256, 73, true), 50598, 45590, 45590, 45590, 128},
	}
	for i, x := range cases {
		want, err := dense(x.a, x.b)
		if err != nil {
			t.Fatal(err)
		}
		z, err := compare(x.a, x.b, want, false)
		if err != nil || z.raw != x.raw || z.image != x.full || z.best != x.selected ||
			z.paid != x.paid || rank65521(x.b) != x.rankB {
			t.Fatal(i, err, z)
		}
		if i == 0 {
			if graphID(x.a) != 0x328076050428a165 || z.defaultRun != 33344 {
				t.Fatal("public graph", z)
			}
		} else if z.lookupRun != 30720 || z.lookupPrep != 33536 {
			t.Fatal("lookup", z)
		}
	}
}

func TestGraphAndCSV(t *testing.T) {
	id := graphID(literal(2, 0, 1, 1, 0))
	data := "c reciprocal pair\np edge 2 2\ne 1 2\ne 2 1\n"
	x, err := readGraph(strings.NewReader(data), 2, 2, id)
	if err != nil || !slices.Equal(x.v, []int64{0, 1, 1, 0}) {
		t.Fatal(x, err)
	}
	for _, bad := range []string{data + "e 2 1\n", "e 1 2", "p edge 2 2\ne 1 0\n", "p edge 2 2\n"} {
		if _, err := readGraph(strings.NewReader(bad), 2, 2, id); err == nil {
			t.Fatal("bad graph accepted", bad)
		}
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := record(w, witnesses()[0], true); err != nil {
		t.Fatal(err)
	}
	w.Flush()
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 2 || len(rows[0]) != len(strings.Split(header, ",")) ||
		rows[0][1] != "AB" || rows[1][1] != "BtAt" {
		t.Fatal(rows, err)
	}
}
