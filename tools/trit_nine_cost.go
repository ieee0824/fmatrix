//go:build ignore

// Exhaust the four private trits on either side of a two-byte code.
// Run directly with go run tools/trit_nine_cost.go.
package main

import (
	"fmt"
)

type vec [5]int
type signal struct {
	r    int
	v    vec
	sign bool
}
type witness struct {
	v     vec
	order [4]int
	site  int
	cost  int
}
type census struct {
	quads, pairs, sign, four, rank int
	cost                           [4]int
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func l1(v vec) int { return abs(v[0]) + abs(v[1]) + abs(v[2]) + abs(v[3]) + abs(v[4]) }

// A fixed shared trit leaves 3^4 different values in the one byte.
// Shifting all private trits from -1..1 to 0..2 preserves collisions.
func unique(v vec) bool {
	var used [256]bool
	for a := 0; a <= 2*v[0]; a += v[0] {
		for b := a; b <= a+2*v[1]; b += v[1] {
			for c := b; c <= b+2*v[2]; c += v[2] {
				for d := c; d <= c+2*v[3]; d += v[3] {
					if used[d] {
						return false
					}
					used[d] = true
				}
			}
		}
	}
	return true
}

func det(a, b, c, d vec) int {
	minor := func(i, j int) int { return c[i]*d[j] - c[j]*d[i] }
	return (a[0]*b[1]-a[1]*b[0])*minor(2, 3) -
		(a[0]*b[2]-a[2]*b[0])*minor(1, 3) +
		(a[0]*b[3]-a[3]*b[0])*minor(1, 2) +
		(a[1]*b[2]-a[2]*b[1])*minor(0, 3) -
		(a[1]*b[3]-a[3]*b[1])*minor(0, 2) +
		(a[2]*b[3]-a[3]*b[2])*minor(0, 1)
}

// Relax all sign choices independently. A free operation must produce
// one of the three additional pure projections, with no helper register.
func cost(r int, prior []int, period int) int {
	matches := func(x int) bool { return (r-x)%period == 0 || (r+x)%period == 0 }
	for _, a := range prior {
		for s := 1; s <= 7; s++ {
			if matches(a << s) {
				return 0
			}
		}
		for _, b := range prior {
			if matches(a+b) || matches(a-b) {
				return 0
			}
		}
	}
	return 1
}

func best(s []signal, needSign bool, period int) (w witness) {
	w.cost = 4
	for i := 1; i < len(s); i++ {
		for j := 1; j < len(s); j++ {
			if i == j {
				continue
			}
			for k := 1; k < len(s); k++ {
				if i == k || j == k {
					continue
				}
				if det(s[0].v, s[i].v, s[j].v, s[k].v) == 0 {
					continue
				}
				var order [4]int
				site := 0
				for h, l := range [4]int{0, i, j, k} {
					order[h] = s[l].r
					if s[l].sign && site == 0 {
						site = order[h]
					}
				}
				if needSign && site == 0 {
					continue
				}
				n := 0
				for h := 1; h < 4; h++ {
					n += cost(order[h], order[:h], period)
				}
				if n < w.cost {
					w = witness{s[0].v, order, site, n}
				}
			}
		}
	}
	return
}

func enumerate(p bool) (out census, opt []witness) {
	step := 2
	if p {
		step = 1
	}
	minCost := 4
	// The parity side has four even magnitudes and an odd share.
	for a := step; 4*a+6*step < 127; a += step {
		for b := a + step; a+3*b+3*step < 127; b += step {
			for c := b + step; a+b+2*c+step < 127; c += step {
				for d := c + step; a+b+c+d < 127; d += step {
					base := vec{a, b, c, d, 0}
					if !unique(base) {
						continue
					}
					out.quads++
					// Precompute residues on just the four private coordinates.
					var all [127]signal
					count := 0
					for r := 1; r <= 127; r++ {
						var v vec
						for j := 0; j < 4; j++ {
							v[j] = int(int8(r * base[j]))
						}
						if l1(v) <= 127 {
							all[count] = signal{r, v, false}
							count++
						}
					}
					for t := 1; t <= 127-l1(base); t += step {
						out.pairs++
						period := 256
						for (a|b|c|d|t)&(256/period) == 0 {
							period /= 2
						}
						var valid [127]signal
						n, sign := 0, false
						for _, x := range all[:count] {
							if 2*x.r >= period {
								break
							}
							m := l1(x.v)
							x.v[4] = int(int8(x.r * t))
							if m+abs(x.v[4]) > 127 {
								continue
							}
							x.sign = abs(x.v[4]) > m
							sign = sign || x.sign
							valid[n] = x
							n++
						}
						if p && !sign {
							continue
						}
						out.sign++
						if n < 4 {
							continue
						}
						out.four++
						w := best(valid[:n], p, period)
						if w.cost == 4 {
							continue
						}
						out.rank++
						out.cost[w.cost]++
						if w.cost < minCost {
							minCost = w.cost
							opt = nil
						}
						if w.cost == minCost {
							opt = append(opt, w)
						}
					}
				}
			}
		}
	}
	return
}

func main() {
	for _, p := range []bool{true, false} {
		x, w := enumerate(p)
		fmt.Printf("P=%t %+v\n", p, x)
		for _, q := range w {
			fmt.Printf("%+v\n", q)
		}
		expect := census{826, 5205, 5205, 15, 4, [4]int{0, 0, 0, 4}}
		if p {
			expect = census{109157, 1996274, 12236, 70, 54, [4]int{0, 0, 7, 47}}
		}
		if x != expect || len(w) != expect.cost[w[0].cost] {
			panic("unexpected enumeration")
		}
	}
}
