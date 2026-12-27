package pascaltable

import (
	"math/big"
	"testing"
)

func TestLinear(t *testing.T) {
	const top = ^uint64(0)
	bill := func(words, runs uint64, v Point) *big.Int {
		x, y := new(big.Int).SetUint64(words), new(big.Int).SetUint64(runs)
		x.Mul(x, new(big.Int).SetUint64(v.Words))
		y.Mul(y, new(big.Int).SetUint64(v.Runs))
		return x.Add(x, y)
	}
	checked := 0
	for n := 1; n <= 14; n++ {
		for k := 0; k <= n; k++ {
			curve := Frontier(n, k, choose(n, k))
			prices := [][2]uint64{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {3, 1}, {1, 3}, {top, top - 1}, {top / 8, top}, {1, top}, {top, 1}}
			// Meet every crossing of two consecutive frontier points.
			for j := 1; j < len(curve); j++ {
				pre, v := curve[j-1], curve[j]
				x, y := v.Runs-pre.Runs, pre.Words-v.Words
				prices = append(prices, [2]uint64{x, y}, [2]uint64{2*x + 1, 2 * y}, [2]uint64{2*x - 1, 2 * y})
			}
			for _, q := range prices {
				v := Linear(n, k, q[0], q[1])
				if Compile(n, k, v) == nil {
					t.Fatal("invalid witness", n, k, q, v)
				}
				ref := bill(q[0], q[1], v)
				for _, w := range curve {
					cmp := bill(q[0], q[1], w).Cmp(ref)
					if cmp < 0 || cmp == 0 && w.Words < v.Words {
						t.Fatal("nonminimal", n, k, q, v, w)
					}
				}
				checked++
			}
		}
	}
	t.Log("shape and price pairs", checked)
	for n := 15; n <= 63; n++ {
		for k := 0; k <= n; k++ {
			for _, price := range []uint64{0, 1, 3, 17, 256, top / 2, top} {
				x := Linear(n, k, price, top)
				if x != Linear(n, n-k, price, top) || Compile(n, k, x) == nil {
					t.Fatal("large", n, k, x)
				}
			}
		}
	}
	if Linear(64, 1, 1, 1) != (Point{}) {
		t.Fatal("invalid shape")
	}
}
