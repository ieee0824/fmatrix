package rowfrontier

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestMaxSourcePrefixes(t *testing.T) {
	rng := rand.New(rand.NewPCG(121, 20261226))
	for code := range 1 << 16 {
		s := newSources(4)
		for i := range 4 {
			for j := range 4 {
				if code>>(4*i+j)&1 != 0 {
					s.out[i] = append(s.out[i], j)
				}
			}
		}
		for repeat := range 2 {
			price := make([]int64, 4)
			for i := range price {
				price[i] = int64(rng.IntN(9)) - 4
			}
			best := [5]int64{0, math.MinInt64, math.MinInt64, math.MinInt64, math.MinInt64}
			var walk func(int, int, int64)
			walk = func(i, used int, total int64) {
				if i == 4 {
					k := bits.OnesCount(uint(used))
					best[k] = max(best[k], total)
					return
				}
				walk(i+1, used, total)
				for _, v := range s.out[i] {
					if used>>v&1 == 0 {
						walk(i+1, used|1<<v, total+price[i])
					}
				}
			}
			walk(0, 0, 0)
			chosen := s.choose(price)
			total := int64(0)
			for i, u := range chosen {
				total += price[u]
				v := s.target[u]
				if v < 0 || s.owner[v] != u || code>>(4*u+v)&1 == 0 || total != best[i+1] {
					t.Fatalf("graph %x repeat %d price %v prefix %v value %d want %v", code, repeat, price, chosen[:i+1], total, best)
				}
			}
			if len(chosen) < 4 && best[len(chosen)+1] != math.MinInt64 {
				t.Fatalf("missed matching %x %v %v", code, chosen, best)
			}
		}
	}
}
