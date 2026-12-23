package corner

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkWindows(t *testing.T, a, b *Matrix, s Incidence, w []Window, limit int) {
	t.Helper()
	got, windows, err := CountWindows(a, b, limit)
	stop := min(len(w), limit)
	if z := slices.Index(w[:stop], Window{}); z >= 0 {
		stop = z + 1
	}
	if err != nil || got != s || !slices.Equal(windows, w[:stop]) {
		t.Fatal(got, s, windows, w[:stop], limit, err)
	}
}

func TestCountWindowsWitness(t *testing.T) {
	for k := 1; k <= 64; k++ {
		for j := range 2 {
			x, y := windowWitness(k-1+j, k+1-j)
			a, _ := Pack(x, 1, len(x))
			b, _ := Pack(y, len(y), 1)
			s, w := pairWindows(linkedSignal(x), linkedSignal(y), k+2)
			checkWindows(t, a, b, s, w, k)
			checkWindows(t, a, b, s, w, math.MaxInt)
		}
	}
}

// Compare both the sparse scan and multidimensional search against
// explicit parent paths on every pair of uncompressed schedules.
func TestCountWindowsGroups(t *testing.T) {
	rng := rand.New(rand.NewPCG(7735, 6876))
	for trial := range 150 {
		k := 6 + rng.IntN(117)
		m, n := 1+rng.IntN(48), 1+rng.IntN(40)
		links := [2][][]linkedInterval{make([][]linkedInterval, m), make([][]linkedInterval, n)}
		var mat [2]*Matrix
		for side, rows := range links {
			raw := make([]int32, len(rows)*k)
			patterns := make([][]int32, 1+rng.IntN(len(rows)))
			if trial%2 == 0 {
				patterns = make([][]int32, len(rows))
			}
			for i := range rows {
				base := i % len(patterns)
				if patterns[base] == nil {
					v := make([]int32, k)
					for j := range v {
						if trial%3 == 1 || rng.IntN(5) != 0 {
							v[j] = int32(1 + rng.IntN(2))
						}
					}
					patterns[base] = v
				}
				level := patterns[base]
				rows[i] = linkedSignal(level)
				for j, v := range level {
					// Identical boundaries with different signed heights.
					v *= int32(2*(i%4) - 3)
					at, stride := i*k+j, k
					if side != 0 {
						at, stride = j*n+i, 1
					}
					if i > 0 {
						v += raw[at-stride]
					}
					raw[at] = v
				}
			}
			if side == 0 {
				mat[side], _ = Pack(raw, m, k)
			} else {
				mat[side], _ = Pack(raw, k, n)
			}
		}
		var want Incidence
		w := make([]Window, 10)
		for _, l := range links[0] {
			for _, r := range links[1] {
				s, v := pairWindows(l, r, len(w))
				want.Overlaps += s.Overlaps
				want.Left += s.Left
				want.Right += s.Right
				for i, g := range v {
					w[i].Left += g.Left
					w[i].Right += g.Right
				}
			}
		}
		for _, limit := range []int{0, 1, 4, len(w)} {
			checkWindows(t, mat[0], mat[1], want, w, limit)
		}
	}
}

func TestCountWindowsEdge(t *testing.T) {
	if _, _, err := CountWindows(nil, nil, 2); err != ErrShape {
		t.Fatal(err)
	}
	a, _ := New(1, math.MaxInt32, []Entry{{0, 0, 1}, {0, 1, -1}, {0, math.MaxInt32 - 1, 1}})
	b, _ := New(math.MaxInt32, 1, []Entry{{0, 0, 1}})
	if _, _, err := CountWindows(a, b, -1); err != ErrWindow {
		t.Fatal(err)
	}
	checkWindows(t, a, b, Incidence{2, 1, 1}, []Window{{1, 0}, {}}, math.MaxInt)
	e, _ := New(math.MaxInt32, math.MaxInt32, nil)
	checkWindows(t, e, e, Incidence{}, []Window{{}}, math.MaxInt)
	const size = 65536
	x, y := windowWitness(2, 4)
	var left, right []Entry
	for i := range int32(size) {
		var u, v int32
		for j := range x {
			if x[j] != u {
				left = append(left, Entry{i, int32(j), int64(x[j] - u)})
			}
			if y[j] != v {
				right = append(right, Entry{int32(j), i, int64(y[j] - v)})
			}
			u, v = x[j], y[j]
		}
	}
	a, err := New(size, len(x), left)
	if err != nil {
		t.Fatal(err)
	}
	b, err = New(len(y), size, right)
	if err != nil {
		t.Fatal(err)
	}
	s, w := pairWindows(linkedSignal(x), linkedSignal(y), 6)
	s.Overlaps <<= 32
	s.Left <<= 32
	s.Right <<= 32
	for i := range w {
		w[i].Left <<= 32
		w[i].Right <<= 32
	}
	checkWindows(t, a, b, s, w, math.MaxInt)
}
