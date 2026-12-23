package corner

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestOptionalTernary(t *testing.T) {
	total := 0
	for k, q := 1, 3; k <= 6; k, q = k+1, 3*q {
		l, r := make([]*Matrix, q), make([]*Matrix, q)
		links := make([][]linkedInterval, q)
		for i := range q {
			x := make([]int32, k)
			for j, v := 0, i; j < k; j, v = j+1, v/3 {
				x[j] = int32(v%3) - 1
			}
			l[i], _ = Pack(x, 1, k)
			r[i], _ = Pack(x, k, 1)
			links[i] = linkedSignal(x)
		}
		for i, a := range l {
			for j, b := range r {
				want, w := pairWindows(links[i], links[j], 1)
				s, got, err := CountOptional(a, b)
				if err != nil || s != want || got != w[0] {
					t.Fatal(k, i, j, s, want, got, w, err)
				}
				total++
			}
		}
	}
	if total != 597870 {
		t.Fatal(total)
	}
}

func TestOptionalMixedOwners(t *testing.T) {
	rng := rand.New(rand.NewPCG(11483, 33982))
	var windows Window
	for trial := range 500 {
		m, n, k := 1+rng.IntN(12), 1+rng.IntN(13), 3+rng.IntN(109)
		x, y := make([]int32, m*k), make([]int32, k*n)
		left, right := make([][]linkedInterval, m), make([][]linkedInterval, n)
		// Build A and B from independent X and Y, then try to recover
		// counts from Pack(A), Pack(B) without those owner schedules.
		for side, count := range []int{m, n} {
			for i := range count {
				v := make([]int32, k)
				for j := range v {
					if trial%4 == side || rng.IntN(3) != 0 {
						v[j] = int32(1 - 2*rng.IntN(2))
					}
					if side == 0 {
						x[i*k+j] = v[j]
						if i > 0 {
							x[i*k+j] += x[(i-1)*k+j]
						}
					} else {
						y[j*n+i] = v[j]
						if i > 0 {
							y[j*n+i] += y[j*n+i-1]
						}
					}
				}
				if side == 0 {
					left[i] = linkedSignal(v)
				} else {
					right[i] = linkedSignal(v)
				}
			}
		}
		var want Window
		for _, l := range left {
			for _, r := range right {
				_, w := pairWindows(l, r, 1)
				want.Left += w[0].Left
				want.Right += w[0].Right
			}
		}
		a, _ := Pack(x, m, k)
		b, _ := Pack(y, k, n)
		s, got, err := CountOptional(a, b)
		if err != nil || got != want {
			t.Fatal(trial, s, got, want, err)
		}
		bounds, e := s.WindowBounds([]Window{got})
		plan, _ := PrepareStars(a, b)
		exact, err := plan.MulWithRank(make([]int64, m*n), make([]StarSlot, plan.WorkLen()))
		if err != nil || e != nil || bounds.Lower > exact || bounds.Upper < exact || bounds.RelativeError() > 0.2 {
			t.Fatal(trial, err, e, bounds, exact)
		}
		windows.Left += got.Left
		windows.Right += got.Right
	}
	t.Log(windows)
}

func TestOptionalLimits(t *testing.T) {
	if _, _, err := CountOptional(nil, nil); err != ErrShape {
		t.Fatal(err)
	}
	const k = math.MaxInt32
	a, _ := New(1, k, []Entry{{0, 0, 1}, {0, 1, -1}, {0, k - 1, 1}})
	b, _ := New(k, 1, []Entry{{0, 0, 1}})
	s, w, err := CountOptional(a, b)
	if err != nil || s != (Incidence{2, 1, 1}) || w != (Window{1, 0}) {
		t.Fatal(s, w, err)
	}
	const size = 1 << 16
	e, f := make([]Entry, 0, 3*size), make([]Entry, 0, size)
	for i := range int32(size) {
		e = append(e, Entry{i, 0, 1}, Entry{i, 1, -1}, Entry{i, 2, 2})
		f = append(f, Entry{0, i, 1})
	}
	a, _ = New(size, 3, e)
	b, _ = New(3, size, f)
	s, w, err = CountOptional(a, b)
	if err != nil || s != (Incidence{1 << 33, 1 << 32, 1 << 32}) || w != (Window{1 << 32, 0}) {
		t.Fatal(s, w, err)
	}
}
