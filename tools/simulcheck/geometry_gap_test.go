package main

import (
	"os"
	"testing"
)

// In the one archived square fallback no position with |r| or |s|>=76
// remains to be fixed. Enumerate all changes consistent with the same
// observed inner product. Measurements motivated this test, so it is
// a diagnostic only, never a selection rule for those measurements.
func TestGeoUnrepairedGap(t *testing.T) {
	const b, deficit = 195, 9970
	matches, smallest := 0, 1<<30
	// Deltas larger than these have |x| or |y|>1024. For |a|<=5,
	// |q|>=6 gives |y|>=6*195-75-5.
	for r := -75; r <= 75; r++ {
		for s := -75; s <= 75; s++ {
			for a := -5; a <= 5; a++ {
				for q := -5; q <= 5; q++ {
					if a == 0 && q == 0 {
						continue
					}
					x, y := r+b*a, s-a+b*q
					if oddAbs(x) > 1024 || oddAbs(y) > 1024 {
						continue
					}
					d := x*x + y*y - r*r - s*s
					smallest = min(smallest, d)
					if d != deficit {
						continue
					}
					matches++
					if oddAbs(a) != 1 || q != 0 || r != -72*a || s != -12*a || x != 123*a || y != -13*a {
						t.Fatalf("also fits deficit: %d %d -> %d %d", r, s, x, y)
					}
				}
			}
		}
	}
	if smallest != 8626 || 2*smallest <= deficit || matches != 2 {
		t.Fatal(smallest, matches)
	}
}

// Regenerate integer answers independently of SGEMM and the energy
// implementation. Check even the number of candidates **without**
// knowing the true sign of the missing contribution.
func TestGeoFallbackInput(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_GEOMETRY") != "1" {
		t.Skip("opt-in large product")
	}
	const n = 1536
	r := drawRows(rectCase{"geometry-1536-a", n, 1024, n, 65553})
	answer := r.want[3]
	size := n * n / 3
	hidden, visible, candidates, left, full := 0, 0, 0, 0, 0
	for i := range size {
		x, y, h := int(answer[i]), int(answer[i+size]), int(answer[i+2*size])
		v := squareNearest(x + 195*(y+195*h))
		a, b := v[0], v[1]
		if oddAbs(a) == 72 && a == 6*b {
			candidates++
		}
		if x == a && y == b {
			if h != v[2] {
				t.Fatal("upper mismatch", i)
			}
			continue
		}
		d := x*x + y*y - a*a - b*b
		full += d
		if oddAbs(a) >= 76 || oddAbs(b) >= 76 {
			visible++
			continue
		}
		hidden++
		left += d
		if i != 261*n+128 || a != 72 || b != 12 || x != -123 || y != 13 || h != -17 || h != v[2] {
			t.Fatal(i, a, b, v[2], x, y, h)
		}
		t.Log("group, column, provisional, direct", i/n, i%n, a, b, v[2], x, y, h)
	}
	t.Log("pattern matches, visible, hidden, deficit, remainder", candidates, visible, hidden, full, left)
	if candidates != 2 || visible != 7 || hidden != 1 || full != 23117 || left != 9970 {
		t.Fatal(candidates, visible, hidden, full, left)
	}
}
