package l1sets

import (
	"math/rand/v2"
	"testing"
)

type access struct {
	line     uint32
	pool, rw int
}

// Direct replay, using an independent slice of MRU-to-LRU IDs in each set.
func testSweep(t *testing.T, accesses []access) {
	t.Helper()
	var s Sweep
	for _, x := range accesses {
		s.Touch(x.line, x.pool, x.rw)
	}
	for shift := 0; shift < Sets; shift++ {
		var direct [Sets][]access
		var count [2]uint32
		for _, x := range accesses {
			at := (int(x.line) + x.pool*shift) % Sets
			set := direct[at]
			pos := 0
			for pos < len(set) && (set[pos].line != x.line || set[pos].pool != x.pool) {
				pos++
			}
			if pos == len(set) {
				count[x.rw]++
				if len(set) < ways {
					set = append(set, x)
				} else {
					pos--
				}
			}
			copy(set[1:], set[:pos])
			set[0] = x
			direct[at] = set
		}
		for rw := range count {
			if got := s.Counts.Floor[rw] + s.Counts.Extra[rw][shift]; got != count[rw] {
				t.Fatalf("shift %d access type %d: got %d want %d", shift, rw, got, count[rw])
			}
		}
	}
}

func TestSweep(t *testing.T) {
	testSweep(t, nil)
	testSweep(t, []access{{127, 0, 1}, {0, 1, 0}, {128, 1, 0}, {256, 1, 0}, {384, 1, 1}, {127, 0, 0}})
	r := rand.New(rand.NewPCG(128, 4))
	for _, n := range []int{1, 2, 5, 31, 128, 1024, 4000} {
		var v []access
		for range 15000 {
			line := r.IntN(n)
			if n <= 31 {
				line *= 128
			}
			v = append(v, access{uint32(line), r.IntN(2), r.IntN(2)})
		}
		testSweep(t, v)
	}
}

func TestOneConflictingShift(t *testing.T) {
	var s Sweep
	for _, x := range []access{{0, 1, 0}, {9, 0, 1}, {137, 0, 0}, {265, 0, 0}, {393, 0, 1}, {0, 1, 1}} {
		s.Touch(x.line, x.pool, x.rw)
	}
	var want Profile
	want.Floor = [2]uint32{3, 2}
	want.Extra[1][9] = 1
	if s.Counts != want {
		t.Fatal(s.Counts)
	}
}
