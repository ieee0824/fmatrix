package roworder

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func maskRows(v []int) [][]uint16 {
	rows := make([][]uint16, len(v))
	for i, x := range v {
		for j := uint16(0); x != 0; j++ {
			if x&1 != 0 {
				rows[i] = append(rows[i], j)
			}
			x >>= 1
		}
	}
	return rows
}

func checkGraph(t *testing.T, rows [][]uint16) {
	t.Helper()
	g := Build(rows)
	pairs := make(map[[2]int]int)
	covered := make([]int, len(rows))
	for _, i := range g.Empty {
		if len(rows[i]) != 0 {
			t.Fatal("not empty")
		}
		covered[i]++
	}
	for i, a := range g.Groups {
		for _, u := range a.Rows {
			covered[u]++
			if len(rows[u]) == 0 || !slices.Equal(rows[u], a.IDs) {
				t.Fatal("wrong group")
			}
		}
		values := make(map[uint16]bool)
		for _, z := range a.IDs {
			values[z] = true
		}
		for j := i + 1; j < len(g.Groups); j++ {
			b := g.Groups[j]
			if len(a.IDs) > len(b.IDs) || slices.Equal(a.IDs, b.IDs) {
				t.Fatal("unsorted or repeated group")
			}
			n := 0
			for _, z := range b.IDs {
				if values[z] {
					n++
				}
			}
			if 2*n > len(a.IDs) {
				pairs[[2]int{i, j}] = len(a.IDs) + len(b.IDs) - 2*n
			}
			d, p := Changes(a.IDs, b.IDs)
			if d != len(a.IDs)-n || p != len(b.IDs)-n {
				t.Fatal("changes")
			}
		}
	}
	for _, v := range covered {
		if v != 1 {
			t.Fatal("row coverage")
		}
	}
	m := int64(len(g.Groups))
	if g.Candidates > m*(m-1)/2 || g.Candidates < int64(len(g.Edges)) {
		t.Fatal("candidate count")
	}
	for _, e := range g.Edges {
		key := [2]int{e.U, e.V}
		if d, ok := pairs[key]; !ok || e.Distance != d {
			t.Fatalf("unexpected edge %+v in %v", e, rows)
		}
		delete(pairs, key)
	}
	if len(pairs) != 0 {
		t.Fatalf("missing edges %v in %v", pairs, rows)
	}
}

func TestGraph(t *testing.T) {
	checkGraph(t, nil)
	checkGraph(t, [][]uint16{{}, {1, 65535}, {65535}, {1, 65535}, {65534, 65535}, {0, 65535}})
	for n := 0; n < 1<<15; n++ {
		v := []int{n & 7, n >> 3 & 7, n >> 6 & 7, n >> 9 & 7, n >> 12 & 7}
		checkGraph(t, maskRows(v))
	}
	r := rand.New(rand.NewPCG(167, 303))
	for z := 0; z < 500; z++ {
		rows := make([][]uint16, 1+r.IntN(40))
		for i := range rows {
			p := 1 + r.IntN(10)
			for j := range 63 {
				if r.IntN(p) == 0 {
					rows[i] = append(rows[i], uint16(j))
				}
			}
		}
		checkGraph(t, rows)
	}
}
