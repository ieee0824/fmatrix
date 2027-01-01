package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Conditional on one fixed left row with w nonzeros, |X| has the
// distribution of the absolute sum of w independent uniform trits.
// These marginal events need not be independent across rows.
func quartetTails(k, threshold int) (conditional []float64, mean, variance float64) {
	ternary := make([]float64, k+2)
	weight := make([]float64, k+1)
	conditional = make([]float64, k+1)
	ternary[0], weight[0] = 1, 1
	for w := 0; w <= k; w++ {
		if w > 0 {
			zero := (ternary[0] + 2*ternary[1]) / 3
			prev := 0.
			for i := w; i >= 1; i-- {
				ternary[i], prev = (ternary[i-1]+ternary[i]+prev)/3, ternary[i]
				weight[i] = (2*weight[i-1] + weight[i]) / 3
			}
			ternary[0], weight[0] = zero, weight[0]/3
		}
		if w >= threshold {
			conditional[w] = 1
		} else {
			for i := threshold - w; i <= w; i++ {
				conditional[w] += 2 * ternary[i]
			}
		}
	}
	for i, p := range conditional {
		mean += p * weight[i]
	}
	for i, p := range conditional {
		variance += weight[i] * (p - mean) * (p - mean)
	}
	return
}

// Given w nonzeros of the right column, let P,N be the number of
// positive and negative products there. On the other k-w coordinates
// U counts the nonzero left entries. W+|X|=2*max(P,N)+U. Compute the
// distribution of max(P,N) by growing the support one entry at a time.
func quartetColumnTails(k, threshold int) ([]float64, float64, float64) {
	triangle := func(p float64) [][]float64 {
		rows := make([][]float64, k+1)
		rows[0] = []float64{1}
		for i := 1; i <= k; i++ {
			row := make([]float64, i+1)
			for j, x := range rows[i-1] {
				row[j] += x * (1 - p)
				row[j+1] += x * p
			}
			rows[i] = row
		}
		return rows
	}
	bin, half := triangle(2./3), triangle(.5)
	for _, row := range half {
		for i := 1; i < len(row); i++ {
			row[i] += row[i-1]
		}
	}
	q, tail := make([]float64, k+1), make([]float64, k+2)
	tail[0] = 1
	for v := 0; v <= k; v++ {
		if s := v - 1; s >= 0 {
			// The threshold a+1 is newly crossed on a plus when P=a,
			// N<=a. The same probability applies to the minus case.
			for a := 0; a <= s; a++ {
				tail[a+1] += (2. / 3) * bin[s][s-a] * half[s-a][min(a, s-a)]
			}
		}
		for u, t := range bin[k-v] {
			q[v] += t * tail[max(0, (threshold-u+1)/2)]
		}
	}
	mean, variance := 0., 0.
	for i, v := range q {
		mean += bin[k][i] * v
	}
	for i, v := range q {
		variance += bin[k][i] * (v - mean) * (v - mean)
	}
	return q, mean, variance
}

// Enumerate all pairs of 2xk and kx2 ternary matrices. For k<=3 this
// also checks every covariance contribution in the full count.
func TestQuartetTailCountVariance(t *testing.T) {
	const m, n = 2, 2
	for k, total := 1, 81; k <= 3; k, total = k+1, total*81 {
		counts := make([][5]int, 2*k+2)
		for z := range total {
			var x [m][n]int
			var w [m]int
			digits := z
			for range k {
				a := [m]int{digits%3 - 1, (digits/3)%3 - 1}
				b := [n]int{(digits/9)%3 - 1, (digits/27)%3 - 1}
				digits /= 81
				for i, u := range a {
					w[i] += oddAbs(u)
					for j, v := range b {
						x[i][j] += u * v
					}
				}
			}
			for limit := 1; limit <= 2*k+1; limit++ {
				hits := 0
				for i, row := range x {
					for _, v := range row {
						if w[i]+oddAbs(v) >= limit {
							hits++
						}
					}
				}
				counts[limit][hits]++
			}
		}
		for limit := 1; limit <= 2*k+1; limit++ {
			_, p, vr := quartetTails(k, limit)
			_, q, vc := quartetColumnTails(k, limit)
			want := m * n * (p*(1-p) + (n-1)*vr + (m-1)*vc)
			got := 0.
			for h, num := range counts[limit] {
				v := float64(h) - m*n*p
				got += v * v * float64(num) / float64(total)
			}
			if math.Abs(p-q) > 1e-13 || math.Abs(got-want) > 1e-13 {
				t.Fatal(k, limit, p, q, got, want)
			}
		}
	}
}

// Post-hoc explanation of the observed number of individual support
// checks in the b=25 study, not a new performance or selection metric.
// The trigger uses the true digit. This agrees with the counter when
// none of the tentative digits needed repair.
func TestQuartetTailClustering(t *testing.T) {
	const m, n = 1152, 1536
	for _, k := range []int{1024, 1152} {
		prob, mean, variance := quartetTails(k, 800)
		if k == 1024 && math.Abs(mean*m*n-18.150385) > 0.00002 {
			t.Fatal(mean * m * n)
		}
		// SD of E[alarms per product | A]. Reusing A four times
		// leaves this contribution to the standard deviation unchanged.
		sd := n * math.Sqrt(m*variance)
		_, q, colVar := quartetColumnTails(k, 800)
		if math.Abs(q-mean) > 1e-13 {
			t.Fatal(mean, q)
		}
		sdTotal := math.Sqrt(m * 4 * n * (mean*(1-mean) + (4*n-1)*variance + (m-1)*colVar))
		t.Logf("K %d SD per product averaged over four and twelve %.8f %.8f", k, sdTotal/4, sdTotal/4/math.Sqrt(3))
		t.Logf("K %d mean %.8f sd of conditional mean %.8f", k, mean*m*n, sd)
		for _, tc := range quartetCases() {
			if tc.k != k {
				continue
			}
			rng := rand.New(rand.NewPCG(tc.seed, uint64(k)))
			top, expectation := 0, 0.
			for range m {
				w := 0
				for range k {
					if rng.IntN(3) != 1 {
						w++
					}
				}
				top = max(top, w)
				expectation += n * prob[w]
			}
			t.Logf("seed %d max W %d contribution of one heaviest row %.8f conditional mean %.8f", tc.seed, top, n*prob[top], expectation)
		}
	}
}

func TestQuartetTailEnumeration(t *testing.T) {
	for k, pow := 1, 9; k <= 6; k, pow = k+1, pow*9 {
		for limit := 1; limit <= 2*k+1; limit++ {
			cond, mean, variance := quartetTails(k, limit)
			count, hit := make([]int, k+1), make([]int, k+1)
			q, p, _ := quartetColumnTails(k, limit)
			if math.Abs(p-mean) > 1e-13 {
				t.Fatal(k, limit, mean, p)
			}
			given := make([]int, k+1)
			sum := 0
			for code := range pow {
				r, w, x, v := code, 0, 0, 0
				for range k {
					a, b := r%3-1, (r/3)%3-1
					r /= 9
					w += oddAbs(a)
					v += oddAbs(b)
					x += a * b
				}
				count[w]++
				if w+oddAbs(x) >= limit {
					hit[w]++
					given[v]++
					sum++
				}
			}
			if math.Abs(float64(sum)/float64(pow)-mean) > 1e-13 {
				t.Fatal(k, limit, mean, sum)
			}
			second := 0.
			for i, p := range cond {
				exact := float64(hit[i]) / float64(count[i])
				if math.Abs(q[i]-float64(given[i])/float64(count[i])) > 1e-13 {
					t.Fatal(k, limit, i, q[i], given[i])
				}
				second += float64(count[i]) / float64(pow) * exact * exact
				if math.Abs(p-exact) > 1e-13 {
					t.Fatal(k, limit, i, p, exact)
				}
			}
			if math.Abs(variance+mean*mean-second) > 1e-13 {
				t.Fatal(k, limit, variance, second)
			}
		}
	}
}
