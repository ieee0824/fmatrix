package main

import (
	"math/bits"
	"slices"
	"testing"

	"fmatrix/orbit"
)

// Each u is stored as floor(1e9 * u). Check the inequalities of the
// finite certificate by integer arithmetic; no floating-point estimate
// of the limiting function is used.
func TestGreedyCertificate(t *testing.T) {
	const scale int64 = 1_000_000_000
	for _, test := range []struct {
		n, j int
		last int64
	}{
		{5, 12, 1030053234},
		{20, 47, 1000254760},
		{100, 234, 1000898200},
		{10000, 23371, 1000048315},
	} {
		n, q := int64(test.n), test.j-test.n
		p := make([]int64, test.j+2)
		var prev int64
		for k := 0; k <= test.j; k++ {
			var num, den int64
			if k <= q {
				h := int64(q - k)
				num, den = h*scale+2*p[k], 2*n+h
			} else {
				num, den = p[k]-p[k-q], n
			}
			u := num / den
			// The explicit range checks also bound the next arithmetic:
			// prefix <= 2e9*23372, numerator < 2e14.
			if den <= 0 || u < prev || u > 2*scale || den*u > num {
				t.Fatal("invalid threshold", test, k, u, num, den)
			}
			p[k+1] = p[k] + u
			prev = u
		}
		if prev < scale || prev != test.last {
			t.Fatal(test, prev)
		}
		t.Logf("N=%d J=%d 1e9*u[J]=%d", test.n, test.j, prev)
	}
}

// Direct static-radius control. All distances are small integers.
// The extra zero site is free and available from the start.
func greedyStatic(a []int64, m, n int) (int, int) {
	dist := make([]int, m*m)
	cost := make([]int, m)
	num, den := make([]int, m), make([]int, m)
	order := make([]int, m)
	for i := range m {
		order[i] = i
		for k, x := range a[i*n : (i+1)*n] {
			if x != 0 {
				cost[i]++
			}
			for j := range m {
				if a[j*n+k] != x {
					dist[i*m+j]++
				}
			}
		}
		ds := slices.Clone(dist[i*m : (i+1)*m])
		slices.Sort(ds)
		sum := cost[i]
		for j, v := range ds {
			sum += v
			if j == 0 || num[i]*(j+1) > sum*den[i] {
				num[i], den[i] = sum, j+1
			}
		}
	}
	slices.SortStableFunc(order, func(i, j int) int {
		return num[i]*den[j] - num[j]*den[i]
	})
	near := slices.Clone(cost)
	fee, opened := 0, 0
	for _, i := range order {
		if near[i]*den[i] > 2*num[i] {
			opened++
			fee += cost[i]
			for j := range near {
				near[j] = min(near[j], dist[i*m+j])
			}
		}
	}
	for _, v := range near {
		fee += v
	}
	return fee, opened
}

func TestGreedyDecoys(t *testing.T) {
	for _, k := range []int{4, 5, 16, 32} {
		m, n := 2*k+3, 6*k+35
		a := make([]int64, m*n)
		// On all-zero data the exact arithmetic tree is uniquely
		// the star. Apply its parent and sign choices to another input.
		p, err := orbit.CompileGroups(a, m, n, nil, 0, orbit.Options{
			Search: orbit.Exact, Objective: orbit.Arithmetic,
		})
		if err != nil || p.Stats().RootEdges != n {
			t.Fatal("star", err)
		}
		want := make([]int, m)
		for i := range m {
			row := a[i*n : (i+1)*n]
			for j := range 15 {
				row[j] = 1
			}
			if i == 1 || i == 2 {
				row[14+i] = 1
			}
			if i >= 3 {
				g := (i - 3) / k
				want[i] = g + 1
				for j := range 9 {
					row[17+9*g+j] = 1
				}
				for j := range 3 {
					row[35+3*(i-3)+j] = 1
				}
			}
		}
		static, count := greedyStatic(a, m, n)
		out, err := p.GreedyGroups(a, m*m)
		if err != nil || count != 1 || static != 24*k+17 || out.Groups != 3 ||
			!slices.Equal(out.Labels, want) || out.Upper != 2*(6*k+65) || out.Lower > out.Upper {
			t.Fatal(k, static, count, out, err)
		}
	}
}

// Two affine-plane incidences give a square, invertible, positive
// family. X is binary, Y=2X+I. Adding column zero of Y to every other
// column makes the dense input. In this test columns are zero-based.
// The specified tree recovers Y exactly, so work with packed X.
func TestGreedyRegular(t *testing.T) {
	for _, test := range []struct {
		q, raw, one, three int
	}{
		{23, 86820, 85761, 25856},
		{31, 219126, 217203, 62074},
		{47, 786466, 782047, 212982},
		{71, 2762486, 2752403, 727234},
	} {
		q := test.q
		if testing.Short() && q > 23 {
			continue
		}
		k := q * q
		m := 2*k + 3
		private, common := 3*q-12, 11*q-25
		first := 5*q + 2 + 2*private
		if first+2*k-common != m || common < 0 || common > k {
			t.Fatal("square", q)
		}
		words := (m + 63) / 64
		x := make([]uint64, m*words)
		bit := func(i, j int) bool {
			return x[i*words+j/64]&(uint64(1)<<uint(j%64)) != 0
		}
		ones := make([]int, 3*m)
		size := [3]int{3, k, k}
		group := func(i int) int {
			if i < 3 {
				return 0
			}
			return 1 + (i-3)/k
		}
		fee := make([]int, m)
		for i := range m {
			g := group(i)
			add := func(j int) {
				x[i*words+j/64] |= uint64(1) << uint(j%64)
				ones[g*m+j]++
				fee[i]++
			}
			for j := range 5 * q {
				add(j)
			}
			if i == 1 || i == 2 {
				add(5*q + i - 1)
			}
			if i >= 3 {
				for j := range private {
					add(5*q + 2 + (g-1)*private + j)
				}
				v := (i - 3) % k
				for a := range q {
					point := a*q + ((v/q)*a+v%q)%q
					if g == 2 && point >= common {
						point += k - common
					}
					add(first + point)
				}
			}
			if !bit(i, i) {
				fee[i]++
			}
		}
		dist := func(i, j int) int {
			if i == j {
				return 0
			}
			d := 0
			for a := range words {
				d += bits.OnesCount64(x[i*words+a] ^ x[j*words+a])
			}
			// The two perturbed positions always differ, even if
			// their underlying binary values were equal.
			if bit(i, i) == bit(j, i) {
				d++
			}
			if bit(i, j) == bit(j, j) {
				d++
			}
			return d
		}
		pick, best := 0, 0
		for j := range 3 {
			// Check the radius equation directly in thirds.
			num := fee[j]
			for i := range 3 {
				num += dist(i, j)
			}
			v := 0
			for i := range m {
				v += max(0, num-3*dist(i, j))
			}
			if v != 3*fee[j] || num >= 3*(2*q-4) || 2*num >= 3*fee[j] {
				t.Fatal("decoy radius", q, j, num)
			}
			if j == 0 || num < best {
				pick, best = j, num
			}
		}
		raw := fee[pick]
		for i := range m {
			d := dist(i, pick)
			raw += d
			if i < 3 {
				continue
			}
			if d >= fee[i] || d > 2*(2*q-4) || fee[i] < 2*q-4 {
				t.Fatal("uncovered", q, i, d)
			}
			if q == 23 {
				for j := 0; j < i; j++ {
					if dist(i, j) < 2*q-4 {
						t.Fatal("pair", i, j)
					}
				}
			}
		}
		one, three := 0, 0
		for j := range m {
			twos := 0
			for g, s := range size {
				n := ones[g*m+j]
				odd := 0
				if group(j) == g {
					odd = 1
					if bit(j, j) {
						n--
					}
				}
				twos += n
				three += s + 1 - max(s+1-n-odd, n, odd)
			}
			one += m + 1 - max(m-twos, twos, 1)
		}
		if raw != test.raw || one != test.one || three != test.three || one > raw {
			t.Fatal(test, raw, one, three)
		}
		ratio := float64(2*one+m-1) / float64(2*three+m-1)
		t.Logf("q=%d m=n=%d one=%d three=%d arithmetic ratio >= %.5f", q, m, one, three, ratio)
	}
}
