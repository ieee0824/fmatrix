package corner

import (
	"math"
	"testing"
)

// Enumerate every ordered composition, independently choosing the
// direction of each block. Count windows by listing each starting
// center, and compute each block's matching by pairing adjacent
// vertices of its path (one extra leaf at the end).
func TestWindowAllFeasibleRanks(t *testing.T) {
	const maxH, maxK = 10, 5
	type key [maxK + 1]Window
	var feasible [maxK + 1]map[key]uint64
	for i := range feasible {
		feasible[i] = make(map[key]uint64)
	}
	visited := 0
	var walk func(int, int, key)
	walk = func(h, rank int, v key) {
		visited++
		var prefix key
		for k, w := range v {
			prefix[k] = w
			feasible[k][prefix] |= 1 << rank
		}
		for b := 1; b <= maxH-h; b++ {
			for side := range 2 {
				next := v
				for i := 0; i < b; i++ {
					for k := 0; k <= maxK && i+k < b; k++ {
						if (side+i)&1 == 0 {
							next[k].Left++
						} else {
							next[k].Right++
						}
					}
				}
				walk(h+b, rank+(b+1)/2, next)
			}
		}
	}
	walk(0, 0, key{})
	if visited != 59049 {
		t.Fatal(visited)
	}
	var checks, rejected int
	for k, all := range feasible {
		for v, mask := range all {
			h := v[0].Left + v[0].Right
			s := Incidence{h, v[0].Left, v[0].Right}
			for extra := 0; extra < 2; extra++ {
				if h > 0 {
					s.Overlaps += uint64(7 * extra)
				}
				got, err := s.WindowBounds(v[1 : k+1])
				if err != nil || got.Upper > h || got.Lower > got.Upper ||
					(1<<(got.Upper+1))-(1<<got.Lower) != mask {
					t.Fatal(k, s, v, got, mask, err)
				}
			}
			checks++
		}
	}
	// Independently try every tuple whose counts decrease on each
	// side. Infeasible tuples must fail, even if the totals alone
	// look plausible.
	const depth = 3
	var visit func(key, int)
	visit = func(v key, k int) {
		if k == depth {
			s := Incidence{v[0].Left + v[0].Right, v[0].Left, v[0].Right}
			_, err := s.WindowBounds(v[1 : k+1])
			if (err == nil) != (feasible[k][v] != 0) {
				t.Fatal(v, err)
			}
			if err != nil {
				rejected++
			}
			return
		}
		for l := uint64(0); l <= v[k].Left; l++ {
			for r := uint64(0); r <= v[k].Right; r++ {
				v[k+1] = Window{l, r}
				visit(v, k+1)
			}
		}
	}
	for h := range uint64(maxH + 1) {
		for l := uint64(0); l <= h; l++ {
			visit(key{{l, h - l}}, 0)
		}
	}
	t.Log(visited, checks, rejected)
}

func TestWindowDirectionalTightening(t *testing.T) {
	x := []int32{1, -1, 1, -1, -1, 1}
	y := []int32{1, 1, -1, -1, 1, 1}
	s, w := pairWindows(linkedSignal(x), linkedSignal(y), 2)
	got, err := s.WindowBounds(w)
	if err != nil || s != (Incidence{6, 3, 3}) || w[0] != (Window{3, 1}) || w[1] != (Window{1, 1}) || got != (RankInterval{3, 3}) {
		t.Fatal(s, w, got, err)
	}
	// Keep both alternating sums and endpoint arithmetic in range.
	const h = math.MaxUint64 - 1
	for k := 0; k < 6; k++ {
		var windows []Window
		for i := 1; i <= k; i++ {
			tail := uint64(h) - uint64(i)
			windows = append(windows, Window{(tail + 1) / 2, tail / 2})
		}
		s := Incidence{h, h / 2, h / 2}
		r, err := s.WindowBounds(windows)
		if err != nil || r.Lower != h/2 || k > 0 && r.Upper != h/2 {
			t.Fatal(k, r, err)
		}
	}
}
