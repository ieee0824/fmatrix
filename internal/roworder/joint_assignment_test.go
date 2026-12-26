//go:build !armprobe

package roworder

import (
	"math/rand/v2"
	"testing"
)

func TestJointAssignment(t *testing.T) {
	rng := rand.New(rand.NewPCG(324, 1226))
	var directed, accepted, cyclic int
	check := func(rows [][]uint16) {
		t.Helper()
		g := Build(rows)
		n := len(g.Groups)
		wantR, wantL := int64(0), int64(0)
		for _, a := range g.Groups {
			wantR += int64(len(a.IDs))
		}
		wantL = wantR - int64(n)
		// Enumerate every matching independently from the arc index.
		var search func(int, int, int64, int64)
		search = func(i, used int, r, l int64) {
			if i == n {
				wantR = min(wantR, r)
				wantL = min(wantL, l)
				return
			}
			search(i+1, used, r, l)
			for j, v := range g.Groups {
				if i == j || used>>j&1 != 0 {
					continue
				}
				x, y := Changes(g.Groups[i].IDs, v.IDs)
				w := int64(len(v.IDs) - x - y)
				if w > 0 {
					search(i+1, used|1<<j, r-w, l-w+1)
				}
			}
		}
		search(0, 0, wantR, wantL)
		a := g.JointAssignment()
		if a.Reads != wantR || a.Relaxed != wantL || a.Bidirectional == 0 && a.Cycles > 0 {
			t.Fatalf("rows %v: matching %+v, expect %d %d", rows, a, wantR, wantL)
		}
		if a.Bidirectional == 0 {
			directed++
		}
		if a.Cycles > 0 {
			if len(a.Plan.Visits) != 0 {
				t.Fatal("returned cyclic plan")
			}
			cyclic++
			return
		}
		accepted++
		masks := make([]int, len(rows))
		for i, row := range rows {
			for _, j := range row {
				masks[i] |= 1 << j
			}
		}
		costOf(t, masks, a.Plan)
		l := a.Plan.Reads
		for _, v := range a.Plan.Visits {
			if v.Start && len(rows[v.Row]) > 0 {
				l--
			}
		}
		if l != wantL {
			t.Fatal("wrong relaxed cost")
		}
	}
	for range 1200 {
		rows := make([][]uint16, rng.IntN(8))
		for i := range rows {
			mask := rng.IntN(1 << 7)
			for j := range 7 {
				if mask>>j&1 != 0 {
					rows[i] = append(rows[i], uint16(j))
				}
			}
		}
		check(rows)
	}
	check(nil)
	check([][]uint16{nil, nil})
	check([][]uint16{{0, 1}, {0, 1, 2}, {0, 1, 2, 3}, {0, 1, 2, 3, 4}, {0, 1, 2, 3, 4, 5}})
	check([][]uint16{{0, 2, 3, 5, 6, 8, 9}, {1, 2, 4, 5, 7, 9}, {3, 4, 5, 8, 9}, {6, 7, 8, 9}})
	if directed == 0 || accepted == directed || cyclic == 0 {
		t.Fatal("insufficient coverage")
	}
	t.Logf("one-way graphs %d, acyclic assignments %d, cyclic assignments %d", directed, accepted, cyclic)
}

func TestJointAssignmentWideOneWay(t *testing.T) {
	all := make([]uint16, 257)
	for j := range all {
		all[j] = uint16(j)
	}
	rows := [][]uint16{all}
	for i := range all {
		rows = append(rows, all[i:i+1])
	}
	g := Build(rows)
	a := g.JointAssignment()
	if a.Cycles != 0 || a.Reads != 513 || a.Relaxed != 256 || a.Bidirectional != 0 {
		t.Fatalf("unexpected result %+v", a)
	}
	// Sharing a singleton with a 257-element row saves one reference. Its
	// 256 additions cost an extra five instructions and two fields.
	if ARMChange(0, 256) != ARMStart(257)+5 {
		t.Fatal("expected a wide update")
	}
}
