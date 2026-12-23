package cyclic

import (
	"math"
	"testing"
)

func value(x Pulse, i, k int) int32 {
	t := (int64(i)*int64(x.Step) + int64(x.Offset)) % int64(k)
	if t < 0 {
		t += int64(k)
	}
	if t < int64(x.Width) {
		return x.Inside
	}
	return x.Outside
}

func TestNormalize(t *testing.T) {
	for k := 1; k <= 32; k++ {
		for a := -k; a <= k; a++ {
			for b := -1; b < k; b++ {
				for w := 0; w <= k; w++ {
					x := Pulse{int32(a), int32(b), int32(w), -7, 2}
					l, _, err := normalize(x, uint32(k), true)
					r, _, e := normalize(x, uint32(k), false)
					if err != nil || e != nil || l.period != r.period || l.total != r.total {
						t.Fatal(x, err, e)
					}
					sum := int64(0)
					for i := range k {
						v := value(x, i, k)
						sum += int64(v)
						z := (r.step*uint32(i) + r.offset) % r.period
						if (l.step*z+l.offset)%l.period != uint32(i)%r.period ||
							(z < r.width && r.in != v || z >= r.width && r.out != v) {
							t.Fatal(k, x, i, v, l, r)
						}
					}
					if sum != int64(k)*l.total/int64(l.period) {
						t.Fatal(k, x, l, sum)
					}
				}
			}
		}
	}
}

func TestPulseLimits(t *testing.T) {
	const k = math.MaxInt32
	for _, a := range []int32{math.MinInt32, -2, 0, 1, 8388608, math.MaxInt32} {
		for _, w := range []int32{0, 1, k - 1, k} {
			x := Pulse{a, math.MinInt32, w, math.MinInt32, math.MaxInt32}
			l, peak, err := normalize(x, k, true)
			r, peak2, e := normalize(x, k, false)
			if err != nil || e != nil || peak != peak2 || peak < math.MaxInt32 {
				t.Fatal(x, peak, err, e)
			}
			for _, i := range []uint32{0, 1, k / 2, k - 1} {
				v := value(x, int(i), k)
				z := (productMod(r.step, i, r.period) + r.offset) % r.period
				if (productMod(l.step, z, l.period)+l.offset)%l.period != i%r.period ||
					(z < r.width && r.in != v || z >= r.width && r.out != v) {
					t.Fatal(x, i, z, l, r)
				}
			}
		}
	}
	for _, w := range []int32{-1, 4} {
		if _, _, err := normalize(Pulse{Width: w}, 3, false); err != ErrPulse {
			t.Fatal(err)
		}
	}
}
