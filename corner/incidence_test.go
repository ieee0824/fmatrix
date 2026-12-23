package corner

import (
	"math"
	"testing"
)

// Collect the first edge from each center directly from two dense
// signals, ignoring the actual heights except for level boundaries.
func enumerateIncidence(x, y []int32) (s Incidence) {
	var usedX, usedY bool
	for t, v := range x {
		a := t == 0 || x[t-1] != v
		b := t == 0 || y[t-1] != y[t]
		if a {
			usedX = false
		}
		if b {
			usedY = false
		}
		if v == 0 || y[t] == 0 || !a && !b {
			continue
		}
		s.Overlaps++
		if b {
			if !usedX {
				s.Left++
				usedX = true
			}
		} else if !usedY {
			s.Right++
			usedY = true
		}
	}
	return
}

func TestCountIncidence(t *testing.T) {
	reach := false
	for k, q := 1, 3; k <= 4; k, q = k+1, q*3 {
		for i := range q {
			x := make([]int32, k)
			for h, v := 0, i; h < k; h, v = h+1, v/3 {
				x[h] = int32(v%3) - 1
			}
			a, _ := Pack(x, 1, k)
			for j := range q {
				y := make([]int32, k)
				for h, v := 0, j; h < k; h, v = h+1, v/3 {
					y[h] = int32(v%3) - 1
				}
				b, _ := Pack(y, k, 1)
				got, err := CountIncidence(a, b)
				want := enumerateIncidence(x, y)
				h, nr, nc, _ := overlapMatrix(x, y)
				rank := uint64(smallRank(h, nr, nc))
				l, u := got.RankBounds()
				if err != nil || got != want || rank < l || rank > u || u > 2*l {
					t.Fatal(err, x, y, got, want, rank, l, u)
				}
				reach = reach || l > 0 && u == 2*l
			}
		}
	}
	if !reach {
		t.Fatal("missing factor two")
	}
	if _, err := CountIncidence(nil, nil); err != ErrShape {
		t.Fatal(err)
	}
	if l, u := (Incidence{math.MaxUint64, math.MaxUint64, 1}).RankBounds(); l != math.MaxUint64 || u != l {
		t.Fatal(l, u)
	}
}

func TestIncidenceWide(t *testing.T) {
	const q = 65536
	const k = math.MaxInt32
	e, f := make([]Entry, q), make([]Entry, q)
	for i := range q {
		e[i] = Entry{int32(i), k - 3, 1}
		f[i] = Entry{k - 4, int32(i), 1}
	}
	// k*q*q is still within signed 64-bit range. Neither the dense
	// inputs nor the 32 GiB result need to exist.
	a, _ := New(q, k, e)
	b, _ := New(k, q, f)
	got, err := CountIncidence(a, b)
	if err != nil || got != (Incidence{1 << 32, 0, 1 << 32}) {
		t.Fatal(got, err)
	}
}
