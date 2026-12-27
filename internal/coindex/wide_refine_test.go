package coindex

import (
	"slices"
	"testing"
)

// Construct all 256 ranks over eight depths. A ninth byte splits one
// leaf after the first two rows, while the remaining 255 parents have not
// yet appeared. A capacity check based only on observed pairs would wait.
func TestInheritedRewind(t *testing.T) {
	const m = 512
	rows := make([]byte, m*9)
	for i := range m {
		for j := range 9 {
			rows[i*9+j] = byte((i >> (8 - j)) & 1)
		}
	}
	var s splitRanks
	if !s.start(rows, 9, 9, Operations) {
		t.Fatal("setup")
	}
	snapshots := [][]byte{slices.Clone(s.rank)}
	for j := 0; j < 8; j++ {
		q, first, last := s.refine(j, 1<<j, 256)
		if q != 2<<j || first >= last {
			t.Fatal("split", j, q)
		}
		snapshots = append(snapshots, slices.Clone(s.rank))
	}
	var used [256]bool
	for _, x := range s.rank {
		used[x] = true
	}
	if slices.Contains(used[:], false) {
		t.Fatal("missing label")
	}
	before := s.stats.Visited
	q, first, last := s.refine(8, 256, 256)
	if q != 0 || first < last || s.stats.Visited-before != 2 {
		t.Fatal("early rejection")
	}
	for j := 7; j >= 0; j-- {
		for i, v := range s.rank {
			if int(v) >= 1<<j {
				s.rank[i] = s.parent[v-1]
			}
		}
		if !slices.Equal(s.rank, snapshots[j]) {
			t.Fatal("lost ancestor", j)
		}
	}
	s.grow(0, 9, 0, 1)
	if !slices.Equal(s.rank, snapshots[0]) {
		t.Fatal("leaked IDs")
	}
}

func TestInheritedPartialFailure(t *testing.T) {
	// With two old classes only a single new label fits.
	s := splitRanks{wideCore: wideCore{n: 1, m: 6, rank: []byte{1, 1, 0, 1, 0, 0}, rows: []byte{2, 3, 5, 3, 6, 7}}}
	q, first, last := s.refine(0, 2, 3)
	if q != 0 || first != 1 || last != 4 || s.parent[1] != 1 || !slices.Equal(s.rank, []byte{1, 2, 0, 2, 0, 0}) {
		t.Fatal("prefix", q, first, last, s.rank)
	}
	if _, _, _, ok := SolveWideSplit(nil, 0, 1, Operations); ok {
		t.Fatal("shape")
	}
}
