package digitwork

import "testing"

const carryCapacity = 1 << 24

// Upper bound for a single fixed integer check, allowing all odd packet
// bases in [65,255] that support arbitrary ternary inputs. All products
// and counters in this exhaustive test are exact integers.
func fixedCarryLimit(k int) (int, int) {
	best, top := 0, 0
	for b := 65; b <= 255; b += 2 {
		if k*(1+b+b*b) > carryCapacity-512 {
			break
		}
		top = b
		w := (k + b/2 - 4) / (b + 1)
		if w < 1 {
			panic("empty collision box")
		}
		images := 1 + w*(b+1)*(carryCapacity/k)
		count := 0
		for images >= (w+1)*(w+1) {
			images /= (w + 1) * (w + 1)
			count++
		}
		best = max(best, count)
	}
	return top, best
}

func fixedCarryMethods(k, b int) (ordinary, extended int) {
	r := b/2 + 4
	low := (k + r) / b
	mid := (k + r + low) / b
	m := 1 + max(1, low, mid)
	power := 1
	for g := 1; g <= 12; g++ {
		power *= m
		if power > 32768 {
			break
		}
		u := (power + b - 2) / b
		l := int64(u+1) * int64((power-1)/(m-1))
		if l*int64(max(k, r)) <= carryCapacity {
			ordinary = g
		}
		// Use all three original rows. Split m^i around the closest
		// multiple of b to make the middle and high coefficients small.
		v := (power + b - 1) / b
		if 2*(b*v-power) < g*(m-1) {
			continue
		}
		var source, provisional int64
		for q := 1; q < power; q *= m {
			y := (q + b/2) / b
			z := energyAbs(b*y - q)
			source += int64(k) * int64(v*q+y+z)
			provisional += int64(r)*int64(v*q+y) + int64(k+m-1)*int64(z)
		}
		if max(source, provisional) <= carryCapacity {
			extended = g
		}
	}
	return ordinary, max(ordinary, extended)
}

func TestCarryFixedRange(t *testing.T) {
	full, combined := 0, 0
	var last [3]int
	start := 133
	for k := start; k <= 2047; k++ {
		b, bound := fixedCarryLimit(k)
		plain, extra := fixedCarryMethods(k, b)
		if plain < 1 || plain > extra || extra > bound {
			t.Fatal(k, b, plain, extra, bound)
		}
		if plain == bound {
			full++
		}
		if extra == bound {
			combined++
		}
		row := [3]int{plain, extra, bound}
		if row != last {
			if k > 133 {
				t.Log(start, k-1, last)
			}
			start, last = k, row
		}
	}
	t.Log(start, 2047, last)
	if full != 1749 || combined != 1813 {
		t.Fatal(full, combined)
	}
}

// Exhaust all low-carry vectors at each additional frontier. For every
// nonzero vector the contribution must exceed ANY admissible middle sum.
func TestCarryThreeWeights(t *testing.T) {
	for _, c := range [][3]int{{255, 2, 12}, {179, 4, 6}, {135, 8, 4}, {133, 8, 4}, {103, 16, 3}} {
		b, m, g := c[0], c[1], c[2]
		power := 1
		for range g {
			power *= m
		}
		v := (power + b - 1) / b
		var visit func(int, int, int)
		visit = func(q, a, f int) {
			if q == power {
				if a != 0 && energyAbs(f) < power || a == 0 && f != 0 {
					t.Fatal(c, a, f)
				}
				return
			}
			y := (q + b/2) / b
			for d := 1 - m; d < m; d++ {
				visit(q*m, a+d*q, f+d*(b*v*q+y))
			}
		}
		visit(1, 0, 0)
	}
}
