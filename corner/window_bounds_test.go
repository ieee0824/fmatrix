package corner

import (
	"math"
	"slices"
	"testing"
)

// Expand just one row-column pair. A mandatory center anchors the
// preceding alternating run, so its side and length determine every
// window in the run. For tests only; this routine lists individual pairs.
func pairWindows(a, b []linkedInterval, k int) (Incidence, []Window) {
	var s Incidence
	w := make([]Window, k)
	for side := range 2 {
		for i, x := range a {
			first := -1
			for j, y := range b {
				if x.containsStart(y.from, side == 0) {
					if first < 0 {
						first = j
					}
					s.Overlaps++
				}
			}
			if first < 0 {
				continue
			}
			if side == 0 {
				s.Left++
			} else {
				s.Right++
			}
			_, length := backwardScore(a, b, i, first, side == 0)
			for d := 1; d <= length; d++ {
				for t := 0; t < min(k, d); t++ {
					if (side+d)%2 == 0 {
						w[t].Left++
					} else {
						w[t].Right++
					}
				}
			}
		}
		a, b = b, a
	}
	return s, w
}

func TestWindowBounds(t *testing.T) {
	var checks [6]int
	for k, q := 1, 3; k <= 6; k, q = k+1, 3*q {
		data := make([][]int32, q)
		links := make([][]linkedInterval, q)
		for i := range data {
			data[i] = make([]int32, k)
			for v, j := i, 0; j < k; j, v = j+1, v/3 {
				data[i][j] = int32(v%3) - 1
			}
			links[i] = linkedSignal(data[i])
		}
		for i, x := range data {
			for j, y := range data {
				s, w := pairWindows(links[i], links[j], len(checks)-1)
				matrix, a, b, _ := overlapMatrix(x, y)
				exact := uint64(smallRank(matrix, a, b))
				for limit := range checks {
					interval, err := s.WindowBounds(w[:limit])
					if err != nil || interval.Lower > exact || interval.Upper < exact ||
						interval.RelativeError() > 1/float64(2*limit+3)+1e-14 ||
						math.Abs(interval.Estimate()-float64(exact)) > interval.RelativeError()*float64(exact)+1e-14 {
						t.Fatal(k, i, j, s, w, limit, exact, interval, err)
					}
					checks[limit]++
				}
			}
		}
	}
	for _, count := range checks {
		if count != 597870 {
			t.Fatal(count)
		}
	}
}

// The path of parents has child counts 1^u, 2, 1^v, 1 (terminal).
// Give every edge one time cell. The last child becomes the next
// parent. Toggle levels to prevent touching intervals from coalescing.
func windowWitness(u, v int) (x, y []int32) {
	var children []int
	for range u {
		children = append(children, 1)
	}
	children = append(children, 2)
	for range v + 1 {
		children = append(children, 1)
	}
	for start := range 2 {
		level := [2]int32{-1, -1}
		level[start] = 1
		if start == 1 {
			x = append(x, 0, 0)
			y = append(y, 0, 1)
		}
		for i, count := range children {
			child := 1 - ((start + i) & 1)
			for range count {
				level[child] = -level[child]
				x = append(x, level[0])
				y = append(y, level[1])
			}
		}
	}
	return
}

func TestWindowMinimax(t *testing.T) {
	for k := 1; k <= 128; k++ {
		var common []Window
		var ranks [2]uint64
		for j := range 2 {
			x, y := windowWitness(k-1+j, k+1-j)
			s, w := pairWindows(linkedSignal(x), linkedSignal(y), k)
			if s != (Incidence{uint64(4*k + 6), uint64(2*k + 2), uint64(2*k + 2)}) ||
				j == 1 && !slices.Equal(w, common) {
				t.Fatal("summary", k, j, s, w, common)
			}
			common = w
			for i, v := range w {
				want := uint64(2 * (k - i))
				if v != (Window{want, want}) {
					t.Fatal(k, j, i, v)
				}
			}
			a, _ := Pack(x, 1, len(x))
			b, _ := Pack(y, len(y), 1)
			p, err := PrepareStars(a, b)
			if err != nil {
				t.Fatal(err)
			}
			rank, err := p.MulWithRank(make([]int64, 1), make([]StarSlot, p.WorkLen()))
			if err != nil {
				t.Fatal(err)
			}
			ranks[j] = rank
			bounds, err := s.WindowBounds(w)
			if err != nil || bounds.Lower != uint64(2*k+2) || bounds.Upper != uint64(2*k+4) ||
				bounds.RelativeError() != 1/float64(2*k+3) {
				t.Fatal(k, j, bounds, err)
			}
		}
		if min(ranks[0], ranks[1]) != uint64(2*k+2) || max(ranks[0], ranks[1]) != uint64(2*k+4) {
			t.Fatal(k, ranks)
		}
	}
}

func TestWindowErrors(t *testing.T) {
	invalid := []struct {
		s Incidence
		w []Window
	}{
		{Incidence{math.MaxUint64, math.MaxUint64, 1}, nil},
		{Incidence{1, 1, 1}, nil},
		{Incidence{1, 0, 0}, nil},
		{Incidence{2, 2, 0}, []Window{{2, 0}}},
		{Incidence{6, 2, 3}, []Window{{0, 1}, {1, 1}}},
		{Incidence{6, 2, 3}, []Window{{2, 2}, {0, 0}}},
	}
	for _, c := range invalid {
		if _, err := c.s.WindowBounds(c.w); err != ErrWindow {
			t.Fatal(c, err)
		}
	}
}

func TestWindowNoInformation(t *testing.T) {
	for i, pair := range [][2][]int32{
		{{1, -1, 0, 0}, {1, 1, 0, 0}},
		{{1, 0, 0, 1}, {1, 0, 1, 1}},
	} {
		s, w := pairWindows(linkedSignal(pair[0]), linkedSignal(pair[1]), 0)
		h, r, c, _ := overlapMatrix(pair[0], pair[1])
		got, err := s.WindowBounds(w)
		if err != nil || s != (Incidence{2, 1, 1}) || smallRank(h, r, c) != i+1 || got != (RankInterval{1, 2}) || got.RelativeError() != 1.0/3 {
			t.Fatal(s, got, err)
		}
	}
}
