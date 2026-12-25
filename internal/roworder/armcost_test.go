package roworder

import (
	"math/rand/v2"
	"testing"
)

func TestARMPrice(t *testing.T) {
	for _, drop := range []int{0, 1, 126, 127, 128, 253, 254, 255, 256, 32767, 32768, 65534} {
		for _, add := range []int{0, 1, 126, 127, 128, 253, 254, 255, 256, 32767, 32768, 65534} {
			for _, shared := range []int{0, 1, 2, 32766, 32767, 32768, 65534} {
				if max(drop, add)+shared > 65535 {
					continue
				}
				v, u := ARMStart(add+shared), ARMStart(drop+shared)
				f, b := ARMChange(drop, add), ARMChange(add, drop)
				if v > u+f || v+b > u+2*f {
					t.Fatal(drop, add, shared)
				}
			}
		}
	}
	r := rand.New(rand.NewPCG(94, 10))
	for j := 0; j < 400; j++ {
		n := 1 + r.IntN(48)
		v := make([]int, n)
		for i := range v {
			v[i] = r.IntN(256)
		}
		rows := maskRows(v)
		b := PriceARM(rows, r.Perm(n))
		costOf(t, v, b.Plan)
		var cost int64
		var prior []uint16
		for _, s := range b.Plan.Visits {
			if s.Start {
				cost += int64(ARMStart(len(rows[s.Row])))
			} else {
				a, c := Changes(prior, rows[s.Row])
				cost += int64(ARMChange(a, c))
			}
			prior = rows[s.Row]
		}
		if cost != b.End || b.Interior > b.End || 3*b.End > 4*b.Interior {
			t.Fatal(b, cost)
		}
	}
}
