package digitwork

import "testing"

func gramTrialAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func gramTrialMod(x, m int) int {
	x %= m
	if x < 0 {
		x += m
	}
	return x
}

// Odd b gives [-h,h]. Even b gives [-b/2,b/2-1].
func gramTrialCenter(x, b int) int {
	return gramTrialMod(x+b/2, b) - b/2
}

func TestGramTrialSeveralDigits(t *testing.T) {
	for _, b := range []int{3, 5, 7} {
		var visit func(int, int, int, int, int)
		visit = func(depth, prev, gap, variation, count int) {
			if (gap == 0) != (count == 0) || gap < variation {
				t.Fatalf("b=%d depth=%d gap=%d variation=%d wrong=%d", b, depth, gap, variation, count)
			}
			if depth == 4 {
				return
			}
			for x := -7; x <= 7; x++ {
				r := gramTrialCenter(x+prev, b)
				carry := (x + prev - r) / b
				wrong := count
				if x != r {
					wrong++
				}
				visit(depth+1, carry, gap+x*x-r*r, variation+gramTrialAbs(carry-prev), wrong)
			}
		}
		visit(0, 0, 0, 0, 0)
	}
}

func TestGramTrialParityRepair(t *testing.T) {
	for _, b := range []int{3, 5, 7, 9, 11} {
		for x := -3 * b; x <= 3*b; x++ {
			for y := -3 * b; y <= 3*b; y++ {
				r := gramTrialCenter(x, b)
				s := gramTrialCenter(y+(x-r)/b, b)
				if (x-r)%2 != 0 || (y-s)%2 != 0 {
					r, s = x, y
				}
				gap := x*x + y*y - r*r - s*s
				if gap < 0 || (gap == 0) != (x == r && y == s) {
					t.Fatalf("squares b=%d true=%d,%d provisional=%d,%d", b, x, y, r, s)
				}
				if gap > 0 && gramTrialAbs(x) < (3*b+1)/2 && gramTrialAbs(y) < (3*b+1)/2 {
					t.Fatalf("parity tail b=%d true=%d,%d", b, x, y)
				}
			}
		}
	}
}

func TestGramTrialSmallResidue(t *testing.T) {
	for _, cfg := range [][3]int{{512, 179, 4}, {640, 161, 4}, {768, 147, 4}, {1024, 127, 8}, {24, 5, 2}} {
		k, b, m := cfg[0], cfg[1], cfg[2]
		table := make([]int, b*m)
		seen := make([]bool, b*m)
		lookup := func(r, a int) int { return (r+b/2)*m + a }
		for v := -b * m / 2; v < b*m/2; v++ {
			i := lookup(gramTrialCenter(v, b), gramTrialMod(v, m))
			if seen[i] {
				t.Fatalf("duplicate index %d for %v", i, cfg)
			}
			seen[i], table[i] = true, v
		}
		for x := -k; x <= k; x++ {
			for _, y := range []int{-k, -b, -b / 2, 0, b / 2, b, k} {
				for _, h := range []int{-k, 0, k} {
					z := x + b*(y+b*h)
					for _, truth := range []int{x, y} {
						r := gramTrialCenter(z, b)
						v := table[lookup(r, gramTrialMod(truth, m))]
						if v != gramTrialCenter(truth, b*m) {
							t.Fatal("residue mismatch")
						}
						// D=|truth| is the smallest possible support. A
						// larger D can only increase the use of direct dots.
						if gramTrialAbs(truth)+gramTrialAbs(v) >= b*m {
							v = truth
						}
						if v != truth || (z-v)%b != 0 {
							t.Fatalf("incorrect digit for %v x,y=%d,%d", cfg, x, y)
						}
						z = (z - v) / b
					}
					if z != h {
						t.Fatalf("top digit %d want %d", z, h)
					}
				}
			}
		}
	}
}

func TestGramTrialGuardedAdd(t *testing.T) {
	for _, s := range []int{2, 3} {
		p := 64 / (s + 1)
		mask := (uint64(1) << s) - 1
		var guardMask uint64
		for i := 0; i < p; i++ {
			guardMask |= mask << (i * (s + 1))
		}
		for x := uint64(0); x <= mask; x++ {
			for y := uint64(0); y <= mask; y++ {
				for i := 0; i < p; i++ {
					shift := i * (s + 1)
					keep := guardMask &^ (mask << shift)
					u, v := keep|(x<<shift), keep|(y<<shift)
					z := (u + v) & guardMask
					for j := 0; j < p; j++ {
						want := (2 * mask) & mask
						if i == j {
							want = (x + y) & mask
						}
						if (z>>(j*(s+1)))&mask != want {
							t.Fatalf("lane leak s=%d i=%d j=%d", s, i, j)
						}
					}
				}
			}
		}
	}
}
