package corner

import "testing"

// Use two rows per code. The first is a sign signal, the second
// entirely zero. Their vertical differences give +/- the same signal.
// Thus even the original A and B use only -1, 0 and 1.
func vectorInputs(d int) (a, b []int32, m, k int) {
	m, k = 2<<d, 5*d+6
	a = make([]int32, m*k)
	b = make([]int32, m*k)
	for code := 0; code < m/2; code++ {
		left, right := int32(1), int32(1)
		for t := range k {
			if t == 1 {
				left = -left
			}
			if t == k-1 {
				right = -right
			}
			for i := 1; i <= d; i++ {
				bit := (code >> (i - 1)) & 1
				if t == 5*i+3-2*bit {
					left = -left
				}
				if t == 5*i+2*bit {
					right = -right
				}
			}
			a[2*code*k+t] = left
			b[t*m+2*code] = right
		}
	}
	return
}

func TestWindowVectorSchedules(t *testing.T) {
	orthogonal := uint64(1)
	total := 0
	for d := 1; d <= 6; d++ {
		left, right, m, k := vectorInputs(d)
		orthogonal *= 3
		a, _ := Pack(left, m, k)
		b, _ := Pack(right, k, m)
		if a.Count() != m*(d+2) || b.Count() != m*(d+2) {
			t.Fatal(d, a.Count(), b.Count())
		}
		s, w, err := CountWindows(a, b, 2*d+3)
		if err != nil || s.Overlaps != uint64((2*d+3)*m*m) || len(w) != 2*d+3 ||
			w[2*d+1] != (Window{4 * orthogonal, 0}) || w[2*d+2] != (Window{}) {
			t.Fatal(d, s, w, err)
		}
		want := uint64((d+1)*m*m) + 4*orthogonal
		bounds, err := s.WindowBounds(w)
		if err != nil || bounds != (RankInterval{want, want}) {
			t.Fatal(s, bounds, err)
		}
		p, err := PrepareStars(a, b)
		if err != nil {
			t.Fatal(err)
		}
		dst := make([]int64, m*m)
		rank, err := p.MulWithRank(dst, make([]StarSlot, p.WorkLen()))
		if err != nil || rank != want {
			t.Fatal(rank, want, err)
		}
		for i := range m {
			for j := range m {
				var sum int64
				for u := range k {
					sum += int64(left[i*k+u] * right[u*m+j])
				}
				if dst[i*m+j] != sum {
					t.Fatal(i, j, sum, dst[i*m+j])
				}
				total++
			}
		}
	}
	if total != 21840 {
		t.Fatal(total)
	}
}
