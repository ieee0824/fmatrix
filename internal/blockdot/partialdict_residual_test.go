//go:build armprobe || chainbench

package blockdot

import (
	"slices"
	"testing"
)

// Independently expand all residual slots into explicit sorted row lists.
// The low-memory planner must preserve the existing paired format exactly.
func checkPartialResidual(t *testing.T, cs []incidenceClass, m, k int) {
	t.Helper()
	a := make([]int8, m*k)
	for i := range a {
		a[i] = int8(i*197 + 131)
	}
	rows := make([]incidenceClass, m)
	for i := range rows {
		rows[i].rows = []uint16{uint16(i)}
	}
	for _, c := range cs {
		for _, i := range c.rows {
			rows[i].slots = append(rows[i].slots, c.slots...)
		}
	}
	for _, row := range rows {
		slices.Sort(row.slots)
	}
	full := Factors4{k: k}
	full.pack(a, rows, RightPaired8)
	want := full.parts
	got := packPartialResidual(a, cs, m, k)
	if got.records != want.records || got.groups != want.groups ||
		got.Bytes() != want.Bytes() || got.WorkLen4() != want.WorkLen4() ||
		!slices.Equal(got.p.desc, want.p.desc) || !slices.Equal(got.p.sparse, want.p.sparse) {
		t.Fatal("different residue", m, k, got.Records(), want.Records())
	}
}

func TestPartialResidual(t *testing.T) {
	// Several classes share rows and use slots in different segments.
	// Some rows and segments are empty. Include unpacked tails and the
	// final slot of the largest allowed inner width.
	cs := []incidenceClass{
		{rows: []uint16{0, 3, 11, 19}, slots: []uint16{0, 7, 8, 4095, 4096, 65533}},
		{rows: []uint16{0, 1, 3, 12, 19}, slots: []uint16{1, 2, 3, 4, 5, 6, 11, 12, 4097, 8192}},
		{rows: []uint16{1, 2, 6}, slots: []uint16{0, 4096, 65533}},
	}
	checkPartialResidual(t, cs, 20, 131068)

	// The final one-based class ID and final row cursor both equal 65535.
	cs = make([]incidenceClass, 65535)
	rows := make([]uint16, 65536)
	for i := range rows {
		rows[i] = uint16(i)
	}
	for i := range len(cs) - 1 {
		cs[i] = incidenceClass{rows: rows[i : i+1], slots: []uint16{1}}
	}
	cs[len(cs)-1] = incidenceClass{rows: rows, slots: []uint16{0}}
	checkPartialResidual(t, cs, 65536, 4)
}
