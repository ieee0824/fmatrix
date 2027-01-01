package main

// One dot product joins two rows with one pair of adjacent columns.
// Three adjacent pairs encode the eight outputs of a 2x4 tile.
type adjacentRule struct{ a, b, d int }

func adjacentChoice(k int, power bool) adjacentRule {
	if k < 1 || k > 1152 {
		panic("adjacent depth")
	}
	if power {
		return adjacentRule{2048, 128, 1024}
	}
	switch {
	case k <= 512:
		return adjacentRule{864, 84, 686}
	case k <= 768:
		return adjacentRule{1250, 100, 800}
	case k <= 1024:
		return adjacentRule{1568, 112, 896}
	default:
		return adjacentRule{1728, 120, 1000}
	}
}
func (v adjacentRule) valid() bool {
	return 64 <= v.b && v.b <= 128 && v.b%2 == 0 && 512 <= v.a && v.a <= 2048 &&
		v.d > 0 && v.b*v.b*v.b == v.a*v.d
}
func (v adjacentRule) xLimit() int { return v.a/2 - 3 }

// Use signed integer division on scalar tails. If all observations
// are finite this computes an endpoint with error at most 1/2.
// No division of a nonfinite result by a digit spacing is needed.
func (v adjacentRule) decode(z [3]int) (x, y [4]int) {
	b := int64(v.b)
	num := (int64(z[2])*b-int64(z[1]))*b + int64(z[0])
	den := b * b * b
	bias := den / 2
	if num < 0 {
		bias = -bias
	}
	p := int((num + bias) / den)
	for i := 3; i >= 0; i-- {
		x[i] = centeredOdd(p, v.a)
		y[i] = (p - x[i]) / v.a
		if i > 0 {
			p = z[i-1] - v.b*p
		}
	}
	return
}
