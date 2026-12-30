package main

import (
	"slices"
	"testing"
)

// trees in main.go lists all left/right tree pairs in increasing root-cut
// order. The Catalan block sizes let us check every minimizer, including
// ties, without importing the planner or making a second tree generator.
func sharpRoots(t *testing.T, all []price, d int, optimalCut, optimum, proxyCut, proxyActual, upper int) {
	t.Helper()
	size := make([]int, d+1)
	size[1] = 1
	for n := 2; n <= d; n++ {
		for left := 1; left < n; left++ {
			size[n] += size[left] * size[n-left]
		}
	}
	if len(all) != size[d] {
		t.Fatalf("d=%d: enumerated %d trees, want %d", d, len(all), size[d])
	}
	best, high, proxy := all[0].trueCost, all[0].upper, all[0].fiveProxy
	for _, v := range all {
		best = min(best, v.trueCost)
		high = min(high, v.upper)
		proxy = min(proxy, v.fiveProxy)
	}
	if best != optimum || high != upper {
		t.Fatalf("d=%d: optimum=%d upper=%d, want %d and %d", d, best, high, optimum, upper)
	}
	start := 0
	for cut := 1; cut < d; cut++ {
		end := start + size[cut]*size[d-cut]
		for _, v := range all[start:end] {
			if v.trueCost == best && cut != optimalCut {
				t.Fatalf("optimal cut %d, want %d, price %+v", cut, optimalCut, v)
			}
			if v.upper == high || v.fiveProxy == proxy {
				if cut != proxyCut || v.trueCost != proxyActual {
					t.Fatalf("proxy or upper witness at %d: %+v, want cut %d and actual %d",
						cut, v, proxyCut, proxyActual)
				}
			}
		}
		start = end
	}
}

func TestSharpFiveColumns(t *testing.T) {
	for _, k := range []int{8, 15, 32} {
		m := k * (k + 1)
		a := make([][]int64, 0, 3*m)
		for i := k + 4; i <= 2*k+4; i++ {
			for j := 3; j <= k+2; j++ {
				for _, xyz := range [3][3]int64{{2, -1, 0}, {2, -2, 1}, {0, 1, -1}} {
					a = append(a, []int64{int64(i), xyz[0] - int64(i), xyz[1],
						int64(j), xyz[2] - int64(j)})
				}
			}
		}
		xs := [][]int64{{1, 1, 1, 1, 1}}
		best, high := 5*m+22*k+13, 6*m+22*k+6
		for _, signed := range []bool{false, true} {
			all := trees(a, xs, signed)
			sharpRoots(t, all, 5, 3, best, 2, high, high)
			for _, v := range all {
				if v.lower == 5*m+22*k+6 && v.trueCost != high {
					t.Fatalf("lower-price witness escaped the bad cut: %+v", v)
				}
				if v.lower < 5*m+22*k+6 || v.fiveProxy < 30*m+120*k+33 ||
					v.upper == high && (v.fiveProxy != 30*m+120*k+33 || v.lower != 5*m+22*k+6) {
					t.Fatalf("five-column price: %+v", v)
				}
			}
		}
	}
}

// The original seven-column instance retains all interval activity counts.
// The histogram variant retains each interval's multiset of complete output
// vectors and the uncentered second moments of all sample coordinates.
func sharpSeven(k int, histogram bool) (a, original, mirror [][]int64) {
	for i := int64(k + 1); i <= int64(2*k+1); i++ {
		for j := int64(1); j <= int64(k); j++ {
			row := []int64{i, i + 1, i + 2, 1, j, j + 1, j + 2}
			if histogram {
				row = []int64{i, 1, i + 1, 1, j, 1, j + 1}
			}
			a = append(a, row)
		}
	}
	values := [3][3]int64{{2, -1, 0}, {2, -2, 1}, {0, 1, -1}}
	if histogram {
		values = [3][3]int64{{2, -1, 0}, {1, -1, 2}, {0, -1, 1}}
	}
	column := func(x, y, z int64) []int64 {
		if histogram {
			return []int64{100, 100 + x, -100, y, 10, 10 + z, -10}
		}
		return []int64{100, -200 - x, 100 + x, y, 10, -20 - z, 10 + z}
	}
	for _, v := range values {
		original = append(original, column(v[0], v[1], v[2]))
		mirror = append(mirror, column(v[2], v[1], v[0]))
	}
	return
}

func sharpSums(row []int64, xs [][]int64, l, r int) (v [3]int64) {
	for h, x := range xs {
		_, v[h] = part(row, x, l, r)
	}
	return
}

func TestSharpSevenColumns(t *testing.T) {
	for _, histogram := range []bool{false, true} {
		for _, k := range []int{15, 24} {
			a, p, q := sharpSeven(k, histogram)
			for l := 0; l < 7; l++ {
				for r := l + 1; r <= 7; r++ {
					// A common cyclic shift must match the whole vector.
					possible := [3]bool{true, true, true}
					for _, row := range a {
						x, y := sharpSums(row, p, l, r), sharpSums(row, q, l, r)
						delta := 0
						for h := range x {
							delta += bit(x[h] != 0) - bit(y[h] != 0)
							for shift := range possible {
								possible[shift] = possible[shift] && x[h] == y[(h+shift)%3]
							}
						}
						if delta != 0 {
							t.Fatalf("activity differs on [%d,%d)", l, r)
						}
					}
					if histogram && !slices.Contains(possible[:], true) {
						t.Fatalf("vector histograms differ on [%d,%d)", l, r)
					}
				}
			}
			if histogram {
				for i := 0; i < 7; i++ {
					for j := 0; j < 7; j++ {
						var delta int64
						for h := range p {
							delta += p[h][i]*p[h][j] - q[h][i]*q[h][j]
						}
						if delta != 0 {
							t.Fatalf("second moment differs at (%d,%d)", i, j)
						}
					}
				}
			}
			m := k * (k + 1)
			high := 6*m + 43*k + 18
			sharpRoots(t, trees(a, p, true), 7, 4, 5*m+43*k+25, 3, high, high)
			best := 5*m + 43*k + 18
			sharpRoots(t, trees(a, q, true), 7, 3, best, 3, best, high)
		}
	}
}

// Two separate marginal views are available: value histograms per physical
// row over the samples, and split activity counts per sample over rows (or
// over the retained signed classes). Neither keeps the row-by-sample join.
func sharpEleven(k int) (a, original, mirror [][]int64) {
	for i := int64(k + 1); i <= int64(2*k+1); i++ {
		for j := int64(1); j <= int64(k); j++ {
			for h := 0; h < 3; h++ {
				row := []int64{i, 0, 0, 0, i + 1, 1, j, 0, 0, 0, j + 1}
				row[1+h], row[7+h] = 1, 1
				a = append(a, row)
			}
		}
	}
	x, z := [3]int64{2, 1, 0}, [3]int64{0, 2, 1}
	for t := 0; t < 3; t++ {
		column := func(x, z [3]int64) []int64 {
			return []int64{100, 100 + x[t], 100 + x[(t+1)%3], 100 + x[(t+2)%3], -100,
				-1, 10, 10 + z[t], 10 + z[(t+1)%3], 10 + z[(t+2)%3], -10}
		}
		original = append(original, column(x, z))
		mirror = append(mirror, column(z, x))
	}
	return
}

func sharpMarginals(a, xs [][]int64, l, cut, r int) (counts [3][6]int) {
	seen := make(map[string]bool)
	for _, row := range a {
		k := key(row[l:r], true)
		for h, x := range xs {
			left, v := part(row, x, l, cut)
			right, w := part(row, x, cut, r)
			if !left || !right {
				continue
			}
			for j, b := range [3]bool{v != 0, w != 0, v+w != 0} {
				counts[h][j] += bit(b)
				counts[h][3+j] += bit(b && !seen[k])
			}
		}
		seen[k] = true
	}
	return
}

func TestSharpBothMarginalViews(t *testing.T) {
	const k = 15
	a, p, q := sharpEleven(k)
	for l := 0; l < 11; l++ {
		for r := l + 1; r <= 11; r++ {
			for _, row := range a {
				x, y := sharpSums(row, p, l, r), sharpSums(row, q, l, r)
				slices.Sort(x[:])
				slices.Sort(y[:])
				if x != y {
					t.Fatalf("row histogram differs on [%d,%d)", l, r)
				}
			}
			for cut := l + 1; cut < r; cut++ {
				if sharpMarginals(a, p, l, cut, r) != sharpMarginals(a, q, l, cut, r) {
					t.Fatalf("sample marginals differ at (%d,%d,%d)", l, cut, r)
				}
			}
		}
	}
	const m = k * (k + 1)
	const high = 18*m + 117*k + 54
	const best = 15*m + 117*k + 54
	sharpRoots(t, trees(a, p, true), 11, 6, best+9, 5, high, high)
	sharpRoots(t, trees(a, q, true), 11, 5, best, 5, best, high)
}

func TestSharpTwoObservations(t *testing.T) {
	values := []int64{0, 1, -1, 2, -2, -1 << 63}
	var inputs [][2]int64
	for _, x := range values {
		for _, y := range values {
			inputs = append(inputs, [2]int64{x, y})
		}
	}
	for _, p := range inputs {
		for _, q := range inputs {
			var left, right, result, both int
			for _, pair := range [2][2]int64{p, q} {
				x, y := pair[0], pair[1]
				left += bit(x != 0)
				right += bit(y != 0)
				result += bit(x+y != 0)
				both += bit(x != 0 && y != 0)
			}
			got := min(left, right) - bit(left == 1 && right == 1 && result == 2)
			if got != both {
				t.Fatalf("paired supports %v and %v: got %d, want %d", p, q, got, both)
			}
		}
	}
}

// A single threshold bit bisects the price interval geometrically.
// Check the squared ratio with integer arithmetic.
func TestSharpOneExtraBit(t *testing.T) {
	for none := 0; none <= 5; none++ {
		for left := 0; left <= 5; left++ {
			for right := 0; right <= 5; right++ {
				for cancel := 0; cancel <= 5; cancel++ {
					for survive := 0; survive <= 5; survive++ {
						n := none + left + right + cancel + survive
						a, b := left+cancel+survive, right+cancel+survive
						u, c := a+b, left+right+survive
						low := max(0, a-c, b-c)
						high := min(a, b, (u-c)/2, n-c)
						lo, hi := 2*u-c-high, 2*u-c-low
						pivot := lo
						for (pivot+1)*(pivot+1) <= lo*hi {
							pivot++
						}
						actual, bound := u+cancel+survive, hi
						if cancel >= 2*u-c-pivot {
							bound = pivot
						}
						if low > cancel || high < cancel || bound < actual || 5*bound*bound > 6*actual*actual {
							t.Fatalf("N=%d left=%d right=%d result=%d cancel=%d", n, a, b, c, cancel)
						}
					}
				}
			}
		}
	}
}
