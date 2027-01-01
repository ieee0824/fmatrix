package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Check every combination of missing observations. Count only
// genuinely ambiguous low digits, not the cost of scanning an alert.
func TestLaddersRecovery(t *testing.T) {
	rng := rand.New(rand.NewPCG(11814, 385))
	for _, v := range []ladderRule{newLadder(2, 32), newLadder(2, 48), newLadder(2, 64), newLadder(3, 12), newLadder(3, 14), newLadder(3, 18)} {
		for trial := range 10000 {
			bound := rng.IntN(v.q)
			var x [7]int
			for j := range 2*v.m + 1 {
				x[j] = rng.IntN(2*bound+1) - bound
			}
			if trial < 2187 {
				key := trial
				bound = v.q / 2
				for j := range 2*v.m + 1 {
					x[j] = (key%3 - 1) * bound
					key /= 3
				}
			}
			z := v.encode(x)
			for mask := range 1 << v.m {
				seen := [7]bool{}
				got := v.recover(z, mask, bound, func(i int) int {
					if seen[i] {
						t.Fatal("double cost", mask, i)
					}
					seen[i] = true
					return x[i]
				})
				if got != x {
					t.Fatal(v, mask, bound, x, got)
				}
				for i := range v.m {
					cut := mask&(1<<i) != 0
					if seen[i] != (cut || oddAbs(x[i])+bound >= v.q) || seen[v.m+i+1] != cut {
						t.Fatal(v, mask, x, seen)
					}
				}
				if seen[v.m] != (mask != 0 || oddAbs(x[v.m])+bound >= v.q) {
					t.Fatal(v, mask, x, seen)
				}
			}
		}
	}
}

// A strict inequality is necessary. The two endpoints in this box
// agree in every observation. Low digit repairs must precede the sum.
func TestLaddersEquality(t *testing.T) {
	for _, v := range []ladderRule{newLadder(2, 32), newLadder(3, 12)} {
		b := v.q / 2
		var x, y [7]int
		x[v.m], y[v.m] = b, -b
		for i := range v.m {
			y[v.m+1+i] = (x[v.m+i] - y[v.m+i]) / v.g
		}
		if v.encode(x) != v.encode(y) || x == y {
			t.Fatal(x, y)
		}
		for _, rhs := range [][7]int{x, y} {
			count := 0
			got := v.recover(v.encode(rhs), 0, b, func(pos int) int { count++; return rhs[pos] })
			if got != rhs || count != 1 {
				t.Fatal(v, rhs, got, count)
			}
		}
	}
	v := newLadder(2, 32)
	x := [7]int{600, -600, 3, 4, 5}
	count := 0
	got := v.recover(v.encode(x), 0, 600, func(pos int) int { count++; return x[pos] })
	if got != x || count != 2 {
		t.Fatal(v, got, count)
	}
}

// Coordinates selected adversarially near the two boundaries where
// floating rounding can change a quotient. Only congruence is required.
func TestLaddersFloat(t *testing.T) {
	rng := rand.New(rand.NewPCG(103109, 377))
	const top = 1 << 24
	const bias = 1.5 * (1 << 23)
	for _, m := range []int{2, 3} {
		lower, upper := 32, 64
		if m == 3 {
			lower, upper = 12, 18
		}
		for g := lower; g <= upper; g += 2 {
			v := newLadder(m, g)
			q := v.q
			for trial := range 25000 {
				var z [3]int
				for i := range m {
					x := rng.IntN(2*top-1) - top + 1
					switch trial % 3 {
					case 0:
						x = (1 - 2*rng.IntN(2)) * (top - 1 - rng.IntN(64))
					case 1:
						x = (x/q)*q + q/2 + rng.IntN(11) - 5
					}
					z[i] = max(1-top, min(top-1, x))
				}
				for _, fused := range []bool{true, false} {
					fma := func(x, y, h float32) float32 {
						if fused {
							return float32(math.FMA(float64(x), float64(y), float64(h)))
						}
						return float32(x*y) + h
					}
					e, total := 0, float32(0)
					for i := m - 1; i >= 0; i-- {
						p := fma(scaledUnit*float32(z[i]), scaledBack/float32(q), bias) - bias
						low := fma(-float32(q), p, float32(z[i]))
						if p != float32(int(p)) || int(low)+q*int(p) != z[i] || oddAbs(int(low)) > q/2+3 {
							t.Fatal(v, z, i, p, low)
						}
						e = int(p) - g*e
						total = fma(-float32(g), total, p)
						if oddAbs(e) >= top || int(total) != e {
							t.Fatal(v, e, total)
						}
					}
					d := fma(total, 1/float32(q), bias) - bias
					a := fma(-float32(q), d, total)
					if int(a)+q*int(d) != e || oddAbs(int(a)) > q/2+3 {
						t.Fatal(v, e, d, a)
					}
				}
			}
		}
	}
}

// For a left row of support n, each true digit is a sum of n trits.
// This also handles the comparison which uses K instead of n.
func ladderTails(k, q int, loose bool) (ambiguous, fallback float64) {
	weight := make([]float64, k+1)
	weight[0] = 1
	for i := range k {
		for j := i + 1; j > 0; j-- {
			weight[j] = (weight[j] + 2*weight[j-1]) / 3
		}
		weight[0] /= 3
	}
	p := make([]float64, 2*k+3)
	off := k + 1
	p[off] = 1
	for n := 0; n <= k; n++ {
		if n > 0 {
			old := 0.
			for j := off - n; j <= off+n; j++ {
				old, p[j] = p[j], (old+p[j]+p[j+1])/3
			}
		}
		b := n
		if loose {
			b = k
		}
		if b >= q {
			fallback += weight[n]
			continue
		}
		tail := 0.
		for d := n; d >= q-b; d-- {
			tail += 2 * p[off+d]
		}
		ambiguous += weight[n] * tail
	}
	return
}

func TestLaddersTails(t *testing.T) {
	for k := 1; k <= 5; k++ {
		count := 1
		for range k {
			count *= 9
		}
		for q := 1; q <= 2*k+1; q++ {
			for _, loose := range []bool{true, false} {
				yes, fail := 0, 0
				for code := range count {
					x, n, key := 0, 0, code
					for range k {
						a, b := key%3-1, key/3%3-1
						x += a * b
						n += oddAbs(a)
						key /= 9
					}
					if loose {
						n = k
					}
					if n >= q {
						fail++
					} else if oddAbs(x)+n >= q {
						yes++
					}
				}
				aa, ff := ladderTails(k, q, loose)
				if math.Abs(aa*float64(count)-float64(yes)) > 1e-6 || math.Abs(ff*float64(count)-float64(fail)) > 1e-6 {
					t.Fatal(k, q, loose, yes, fail, aa, ff)
				}
			}
		}
	}
}
