package digitwork

import "testing"

// Independent of the sorting rule. Enumerate which three labelled rows
// share the first group, then allow all six orders within each group.
func TestPostRegroupMargin(t *testing.T) {
	const limit = 1 << 25
	w := [6]int{226, 256, 256, 256, 274, 274}
	minCost := func(group [3]int, s int) int64 {
		v := int64(1 << 62)
		for i := range 3 {
			for j := range 3 {
				if i == j {
					continue
				}
				x, y, z := group[i], group[j], group[3-i-j]
				a := x + min(x, s)
				b := y + min(y, s)
				c := z + min(z, s)
				cost := int64(a) + int64((a+1)|1)*(int64(b)+int64((b+1)|1)*int64(c))
				v = min(v, cost)
			}
		}
		return v
	}
	maxCost := func(g1, g2 [3]int, s int) int64 {
		return max(minCost(g1, s), minCost(g2, s))
	}
	best, partitions, extremes := -1, 0, -1
	for i := 1; i < 5; i++ {
		for j := i + 1; j < 6; j++ {
			left := [3]int{w[0], w[i], w[j]}
			var right [3]int
			r := 0
			for q := 1; q < 6; q++ {
				if q != i && q != j {
					right[r] = w[q]
					r++
				}
			}
			partitions++
			s := -1
			for s < 384 && maxCost(left, right, s+1) <= limit {
				s++
			}
			for _, g := range [][3]int{left, right} {
				if postOrderMax(g[:], 384, limit, true) < s {
					t.Fatalf("order for %v fails at %d", g, s)
				}
			}
			best = max(best, s)
			if i == 3 && j == 5 {
				extremes = s
				if maxCost(left, right, s) != 33_041_924 || maxCost(left, right, s+1) != 33_557_283 {
					t.Fatal("extreme pair costs", left, right, s)
				}
			}
			if i == 4 && j == 5 && (s != 64 || maxCost(left, right, s) != 33_442_010 || maxCost(left, right, s+1) != 33_953_709) {
				t.Fatal("regrouped costs", left, right, s)
			}
		}
	}
	if partitions != 10 || best != 64 || extremes != 58 {
		t.Fatal(partitions, best, extremes)
	}
}
