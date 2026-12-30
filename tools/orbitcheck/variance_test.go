package main

import (
	"math"
	"testing"
)

// Finite checks for ORBIT_SHIFT_VARIANCE.md. A move and its inverse
// have distinct labels even when they lead to the same vertex.
func varianceStep(q, v, move int) int {
	x, y := v%q, v/q
	sign := 1 - 2*(move&1)
	d := (move >> 1) & 1
	if move < 4 {
		x = (x + sign*(2*y+d) + 2*q) % q
	} else {
		y = (y + sign*(2*x+d) + 2*q) % q
	}
	return q*y + x
}

// Count labelled non-backtracking paths literally and by the vertex
// recurrence. The first subtraction has coefficient 8, not 7.
func TestVarianceEndpoints(t *testing.T) {
	for q := 2; q <= 4; q++ {
		n := q * q
		var counts [5][]int
		for j := range counts {
			counts[j] = make([]int, n*n)
		}
		for root := range n {
			var walk func(int, int, int)
			walk = func(v, last, j int) {
				counts[j][root*n+v]++
				if j == len(counts)-1 {
					return
				}
				for move := range 8 {
					if move == last^1 {
						continue
					}
					u := varianceStep(q, v, move)
					if varianceStep(q, u, move^1) != v {
						t.Fatal("inverse", q, v, move)
					}
					walk(u, move, j+1)
				}
			}
			walk(root, 8, 0)
		}
		for j := 2; j < len(counts); j++ {
			scale := 7
			if j == 2 {
				scale = 8
			}
			for i := range n {
				for h := range n {
					want := -scale * counts[j-2][i*n+h]
					for v := range n {
						want += counts[1][i*n+v] * counts[j-1][v*n+h]
					}
					if counts[j][i*n+h] != want {
						t.Fatal(q, j, i, h, counts[j][i*n+h], want)
					}
				}
			}
		}
	}
}

func varianceC(a int) float64 {
	lambda := 5 * math.Sqrt2 / 8
	hi := (8*lambda + math.Sqrt(22)) / 14
	lo := (8*lambda - math.Sqrt(22)) / 14
	c := (lambda - lo) / (hi - lo)
	series := func(x float64) float64 {
		y := math.Pow(x, float64(a))
		return y / (1 - y)
	}
	return 1 + 2*(c*series(hi)+(1-c)*series(lo))
}

func varianceBeta(k int) float64 {
	t := k / 8
	q := int(math.Sqrt(float64(k + 1)))
	return 1 + float64(min(t, (4*t+q+1)/(q+2)))/float64(t)
}

func TestVarianceSpectrum(t *testing.T) {
	// A sample of real eigenvalues checks the estimate on the paired
	// covariance matrix. In particular no absolute gap is assumed at -1.
	lambda := 5 * math.Sqrt2 / 8
	edge := math.Sqrt(7) / 4
	grid := []float64{-1, -lambda, -edge, 0, edge, lambda}
	for i := range 1001 {
		grid = append(grid, -1+(1+lambda)*float64(i)/1000)
	}
	for _, tc := range []struct{ stride, observations int }{
		{1, 1352}, {3, 488}, {5, 312}, {7, 240}, {9, 200}, {11, 176},
	} {
		a, c := tc.stride, varianceC(tc.stride)
		k := 8
		for k <= tc.observations && varianceBeta(k)*c > .01*float64(k) {
			k += 8
		}
		if k != tc.observations {
			t.Fatal("eta=0.1", a, k)
		}
		for _, x := range grid {
			const size = 64
			r := make([]float64, a*(size-1)+1)
			r[0], r[1] = 1, x
			for j := 2; j < len(r); j++ {
				r[j] = (8*x*r[j-1] - r[j-2]) / 7
			}
			// Sum absolute entries in a two-sided extension of a
			// row indexed by one consecutive pair of observations.
			total := math.Abs(2 + 2*r[a])
			for i := 2; i < size; i += 2 {
				total += 2 * math.Abs(r[a*(i-1)]+2*r[a*i]+r[a*(i+1)])
			}
			if total > 2*c+1e-10 {
				t.Fatal("paired bound", a, x, total, 2*c)
			}
		}
	}
}

// One weighted row per vertex and observation, using a palindrome
// of consecutive equal pairs. Row and observation indices start at 0.
func varianceSlot(m, q, k, j, v int) (int, int) {
	d := m - q*q
	h := min(j, k-1-j)
	first := 2 * d * (h / 4)
	if v < d {
		return (first + 2*v + (h/2)%2) % m, 2
	}
	return (first + d + v) % m, 1
}

func TestVarianceSlots(t *testing.T) {
	for _, k := range []int{8, 16, 48, 80} {
		for m := k + 1; m <= k+50; m++ {
			q := int(math.Sqrt(float64(m)))
			sum, energy := make([]int, m), make([]int, m)
			for j := range k {
				for v := range q * q {
					i, w := varianceSlot(m, q, k, j, v)
					a, b := varianceSlot(m, q, k, j^1, v)
					c, d := varianceSlot(m, q, k, k-1-j, v)
					if a != i || c != i || w != b || w != d {
						t.Fatal("schedule", m, k, j, v)
					}
					sum[i] += w
					energy[i] += w * w
				}
			}
			for i := range m {
				if sum[i] != k || float64(energy[i]) > varianceBeta(k)*float64(k)+1e-10 {
					t.Fatal("row weights", m, k, i, sum[i], energy[i])
				}
			}
		}
	}
}

// The integer dynamic program counts all walks without storing the
// sequences. Its state is enough for binary differences and stride 1.
func varianceHist(m, k, period, cut int, half bool) [4]int64 {
	type key struct{ v, last, mass, ones int }
	q := int(math.Sqrt(float64(m)))
	push := func(out map[key]int64, j, v, last, mass, ones int, n int64) {
		i, w := varianceSlot(m, q, k, j, v)
		if i%period < cut {
			ones += w
		}
		out[key{v, last, mass + w, ones}] += n
	}
	st := make(map[key]int64)
	for v := range q * q {
		push(st, 0, v, 8, 0, 0, 1)
	}
	for j := 1; j < k; j++ {
		next := make(map[key]int64)
		for p, n := range st {
			for move := range 8 {
				if move == p.last^1 || half && j == k/2 && move&1 != 0 {
					continue
				}
				push(next, j, varianceStep(q, p.v, move), move, p.mass, p.ones, n)
			}
		}
		st = next
	}
	var z [4]int64
	for p, n := range st {
		z[0] += n
		z[1] += n * int64(p.mass)
		z[2] += n * int64(p.ones)
		z[3] += n * int64(min(p.ones, p.mass-p.ones))
	}
	return z
}

func TestVarianceWalk(t *testing.T) {
	for _, tc := range []struct {
		m, k, period, cut int
		loss              int64
	}{
		{9, 8, 2, 1, 11973664},
		{10, 8, 2, 1, 13381890},
		{13, 8, 5, 2, 15311123},
		{15, 8, 3, 1, 15897966},
		{17, 16, 3, 1, 246337258607251},
		{19, 16, 2, 1, 319193452681015},
		{23, 16, 5, 4, 173368341688658},
		{25, 16, 2, 1, 436053283986632},
		{25, 16, 25, 1, 43293020518144},
		{10, 8, 1, 0, 0},
	} {
		m, k := tc.m, tc.k
		q := int(math.Sqrt(float64(m)))
		w := int64(4)
		for i := 2; i < k; i++ {
			w *= 7
		}
		s := int64(k) * w
		ones := 0
		for i := range m {
			if i%tc.period < tc.cut {
				ones++
			}
		}
		want := [4]int64{int64(q*q) * w, int64(m) * s, int64(ones) * s, tc.loss}
		for _, half := range []bool{true, false} {
			got := varianceHist(m, k, tc.period, tc.cut, half)
			if got != want {
				t.Fatal(m, k, tc.period, tc.cut, half, got, want)
			}
			for i := range want {
				want[i] *= 2
			}
		}
		maximum := int64(min(ones, m-ones)) * s
		beta := varianceBeta(k)
		if q*q == m {
			beta = 1
		}
		rho := math.Sqrt(beta * varianceC(1) / float64(k))
		if tc.loss > maximum || float64(tc.loss) < (1-rho)*float64(maximum)-1 {
			t.Fatal("bounds", m, k, tc.loss, maximum)
		}
	}
}

func TestVarianceWeightedExpansion(t *testing.T) {
	// Invert on weighted slots, then check by comparing the columns
	// with uint64 differences and a separate explicit list of copies.
	for _, weights := range [][]int{{2}, {1, 2}, {2, 2, 1, 2}, {3, 1, 2, 1, 1}, {2, 1, 2, 2, 1, 1}} {
		n := len(weights)
		parts := shiftParts(n)
		coeffSum := 0
		for i, p := range parts {
			repeated := make([]int, 0)
			for j, w := range weights {
				for range w {
					repeated = append(repeated, p.label[j])
				}
			}
			best := 0
			for a := range p.sets {
				num := 0
				for _, b := range repeated {
					if a == b {
						num++
					}
				}
				best = max(best, num)
			}
			parts[i].loss = len(repeated) - best
			parts[i].coeff = parts[i].loss
			for _, finer := range parts[:i] {
				refines := true
				for j, a := range finer.label {
					for h := 0; h < j; h++ {
						if finer.label[h] == a && p.label[h] != p.label[j] {
							refines = false
						}
					}
				}
				if refines {
					parts[i].coeff -= finer.coeff
				}
			}
			coeffSum += parts[i].coeff
		}
		if coeffSum != 0 {
			t.Fatal(weights, coeffSum)
		}
		for _, p := range parts {
			x, y := make([]uint64, n), make([]uint64, n)
			for i, a := range p.label {
				x[i] = uint64(i)*0x8000000000000001 - 1
				y[i] = x[i] + uint64(a)*0x8000000000000003
			}
			u, v := 0, 0
			for _, r := range parts {
				if !shiftSame(x, y, r) {
					u += max(-r.coeff, 0)
					v += max(r.coeff, 0)
				}
			}
			if u-v != p.loss || p.loss == 0 && u != 0 {
				t.Fatal(weights, p.label, u, v, p.loss)
			}
		}
	}
}
