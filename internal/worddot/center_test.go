package worddot

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCenteredMinimax(t *testing.T) {
	count, products := 0, 0
	const w = 2
	for k := 1; k <= 5; k++ {
		x := make([]int8, k)
		size := 1
		for range k {
			size *= 5
		}
		for id := range size {
			v := id
			for i := range k {
				x[i] = int8(v%5 - 2)
				v /= 5
			}
			s := centeredEdge(x, 1, 0, 0, k, 0, -1, 1, Median, w, allowance{})
			cost, _ := s.width(Dyadic)
			// Every integral offset in the data range and power of two.
			best := math.MaxInt
			for base := -2; base <= 2; base++ {
				for step := 1; step <= 8; step *= 2 {
					sum := 0
					for _, a := range x {
						r := int(a) - base
						if r%step != 0 {
							sum = math.MaxInt
							break
						}
						sum += max(r, -r) / step
					}
					best = min(best, sum)
				}
			}
			if int(cost) != best {
				t.Fatal("common factor", x, s, cost, best)
			}
			var lo, hi [16]int
			for i := range lo {
				lo[i], hi[i] = math.MaxInt, math.MinInt
			}
			// Each combination of a_t in [-2,1]. Bin by sum+2*k.
			for i := 0; i < 1<<(k*w); i++ {
				z := i
				value, total := 0, 0
				for _, v := range x {
					total += z & 3
					value += (z&3 - 2) * int(v)
					z >>= w
				}
				lo[total] = min(lo[total], value)
				hi[total] = max(hi[total], value)
				products++
			}
			width := int(s.pos+s.neg) * 3
			mid := 3 * k / 2
			for i := 0; i <= 3*k; i++ {
				if hi[i]-lo[i] > width || i == mid && hi[i]-lo[i] != width {
					t.Fatal("width", x, i, s, hi, lo)
				}
			}
			count++
		}
	}
	t.Log("vectors", count, "conditional sums evaluated", products)
}

func TestAffineProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(710, 5355))
	const m = 11
	for _, w := range []int{1, 2, 4} {
		q := PanelLen(w)
		for _, k := range []int{1, 7, 8, 15, 32, 33, 128, 257, 519} {
			for _, n := range []int{1, 2, 3, 4, 5, 7, 12} {
				a, x := sample(w, m, k, n)
				l, err := PackCentered(a, m, k, w, q)
				if err != nil || l.Bytes() != m*((k+7)/8)*w+2*m*((k+q-1)/q) {
					t.Fatal(err, w, k, n)
				}
				for kind := range 4 {
					for t := range k {
						base := r.IntN(128) - 64
						for c := range n {
							offset := c*3 - 11
							switch kind {
							case 1:
								x[t*n+c] = int8(offset)
							case 2:
								x[t*n+c] = int8(base + offset + r.IntN(3) - 1)
							case 3:
								if c%2 == 1 {
									x[t*n+c] = -128
								} else {
									x[t*n+c] = 127
								}
								if t%5 == 0 {
									x[t*n+c] = -128
								}
							}
						}
					}
					want := dense(a, x, m, k, n)
					for _, mode := range []Mode{First, Median} {
						dst := make([]int32, m*n)
						work := make([]uint32, l.WorkLen(8))
						stats, err := l.MulTree(dst, x, n, 4, mode, false, work)
						if err != nil || !slices.Equal(dst, want) {
							t.Fatal(w, m, k, n, kind, mode, stats, err)
						}
						if kind == 1 && n >= 3 && (stats.Together == 0 || stats.Split != 0) {
							t.Fatal("constant", stats)
						}
					}
				}
			}
		}
	}
}

func TestCenteredExtremeAndGuards(t *testing.T) {
	a, x := sample(1, 9, 256, 4)
	plain, _ := Pack(a, 9, 256, 1)
	full, _ := PackCentered(a, 9, 256, 1, 256)
	if full.sums[0] != -256 {
		t.Fatal(full.sums[0])
	}
	buf := make([]uint32, plain.WorkLen(8))
	dst := make([]int32, 36)
	if _, err := plain.MulTree(dst, x, 4, 4, Median, false, buf); err != ErrLayout {
		t.Fatal(err)
	}
	if _, err := full.MulTree(dst, x, 4, 4, Median, true, buf); err != ErrLayout {
		t.Fatal(err)
	}
	if testing.AllocsPerRun(10, func() {
		if _, err := full.MulTree(dst, x, 4, 4, Median, false, buf); err != nil {
			panic("affine")
		}
	}) != 0 {
		t.Fatal("allocated")
	}
}
