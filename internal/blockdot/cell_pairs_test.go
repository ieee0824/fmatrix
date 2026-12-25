//go:build chainbench

package blockdot

import (
	"slices"
	"testing"
)

// For four rows of one cell, enumerate every zero/nonzero pattern.
// Try every possible matching directly on the original bytes.
func TestCellPairOptimum(t *testing.T) {
	perms := [3][4]int{{0, 1, 2, 3}, {0, 2, 1, 3}, {0, 1, 3, 2}}
	for mask := range 1 << 16 {
		var src [16]int8
		for i := range src {
			if mask&(1<<i) != 0 {
				src[i] = int8(17*i-128) | 1
			}
		}
		p := &Patch4{Slice4: Slice4{m: 4, k: 4, desc: make([]uint32, 4)}}
		best, nmin := 0, 9
		var expected []uint32
		var counts []uint32
		for c, perm := range perms {
			var records []uint32
			var desc []uint32
			for i := range 4 {
				before := len(records)
				for j := range 2 {
					x := uint32(uint8(src[4*i+perm[j]])) | uint32(uint8(src[4*i+perm[j+2]]))<<8
					if x != 0 {
						records = append(records, x|uint32(j)<<20)
					}
				}
				desc = append(desc, uint32(len(records)-before))
			}
			if c == 0 {
				p.sparse = slices.Clone(records)
				copy(p.desc, desc)
			}
			if len(records) < nmin {
				best, nmin = c, len(records)
				expected, counts = records, desc
			}
		}
		q := chooseCells(p, 0)
		if int(q.code(0)) != best || !slices.Equal(p.sparse, expected) || !slices.Equal(p.desc, counts) {
			t.Fatalf("mask %04x: got %v, %v (%d) want %v, %v (%d)", mask, p.sparse, p.desc, q.code(0), expected, counts, best)
		}
	}
}

func TestCellPairCounterexample(t *testing.T) {
	const k = 48
	a := make([]int8, k*3)
	for _, j := range []int{0, 1, 20, 40, k, k + 1, k + 20, k + 40, 2 * k, 2*k + 2} {
		a[j] = 1
	}
	p, err := PackChain4(a, 3, k, false, false)
	if err != nil || !slices.Equal(p.desc, []uint32{4, 4, 1}) {
		t.Fatal(p, err)
	}
	q := chooseCells(p, 0)
	if q.code(0) != 1 || !slices.Equal(p.desc, []uint32{3, 3, 2}) {
		t.Fatal(q, p.desc)
	}
}

func TestCellPairVoteRespectsCuts(t *testing.T) {
	// An isolated ac pair votes for identity. A dense cell with ab in
	// each of the other rows must not be tallied.
	p := &Patch4{Slice4: Slice4{m: 3, k: 16, desc: []uint32{1, denseFlag | 8, denseFlag | 8},
		sparse: []uint32{0x817f}, dense: make([]int8, 32)}}
	for i := range 2 {
		p.dense[16*i], p.dense[16*i+1] = 2, 3
	}
	if got := chooseCells(p, 0); got.code(0) != 0 || len(p.sparse) != 1 {
		t.Fatal(got, p.sparse)
	}
}
