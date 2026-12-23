package corner

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestScaleBounds(t *testing.T) {
	r := rand.New(rand.NewPCG(612, 36196))
	var large, small, medium int
	for trial := range 2700 {
		k, h := 1+r.IntN(14), 1<<r.IntN(5)
		m, n := 3, 5
		x, y := make([]int32, m*k), make([]int32, n*k)
		for i := range m + n {
			s := r.IntN(13)
			if trial%3 != 0 {
				s = r.IntN(3)
			}
			for j := range k {
				v := int32(r.IntN(55)-24) << s
				if trial%3 == 1 {
					v *= 121
				}
				if trial%3 == 2 {
					v *= 7111
				}
				if i < m {
					x[i*k+j] = v
				} else {
					y[j*n+i-m] = v
				}
			}
		}
		e, f := make([]Entry, 0), make([]Entry, 0)
		for j := range k {
			for i := range m {
				v := x[i*k+j]
				if j > 0 {
					v -= x[i*k+j-1]
				}
				if v != 0 {
					e = append(e, Entry{int32(i), int32(j * h), int64(v)})
				}
			}
			for i := range n {
				v := y[j*n+i]
				if j > 0 {
					v -= y[(j-1)*n+i]
				}
				if v != 0 {
					f = append(f, Entry{int32(j * h), int32(i), int64(v)})
				}
			}
		}
		a, _ := New(m, k*h, e)
		b, _ := New(k*h, n, f)
		plan, err := PrepareSwitches(a, b)
		if err != nil {
			t.Fatal(trial, err)
		}
		shifts := scalePrefix(plan.events, m+n+2)
		_, d := commonShear(plan.events)
		lo, hi := scaledBounds(a, b, plan.events, shifts, d)
		if lo+hi >= wordLimit {
			large++
			continue
		}
		if lo+hi < 1<<16 {
			small++
		} else {
			medium++
		}
		for i := range m {
			for j := range n {
				var sum int64
				for u := range k {
					sum += int64(x[i*k+u]) * int64(y[u*n+j]) * int64(h)
				}
				s := d
				if shifts != nil {
					s += shifts[i+2] + shifts[m+2+j]
				}
				q := sum >> s
				if q<<s != sum || q < -int64(lo) || q > int64(hi) {
					t.Fatal(trial, i, j, sum, s, q, lo, hi)
				}
			}
		}
	}
	if small == 0 || large == 0 || medium == 0 {
		t.Fatal(small, medium, large)
	}
}

func TestScaledSaturation(t *testing.T) {
	const limit = uint64(1) << 62
	for _, v := range []struct{ a, b, w uint64 }{
		{0, math.MaxUint64, 0},
		{3, limit / 3, limit - 1},
		{math.MaxUint64, math.MaxUint64, limit},
		{1 << 32, 1 << 32, limit},
	} {
		if got := mulLimit(v.a, v.b, limit); got != v.w {
			t.Fatal(v, got)
		}
	}
}
