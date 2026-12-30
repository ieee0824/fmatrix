package main

import "testing"

// For 2 by 3 ternary arrays, the smallest uniform bound on the positive
// test weights is five. A zero weight simply leaves that coordinate out.
// The proof for arbitrary rank and this sharp tiny case is in MERGE_RECLASS.
type tiny [3][2]int

func (a tiny) describe() (profile [8]int, basis [3]int) {
	pivot := 1
	for j, v := range a {
		if v != [2]int{} {
			profile[1<<j] = 1
		}
		if v[0] != 0 {
			pivot = 0
		}
	}
	for j := range 3 {
		k, h := (j+1)%3, (j+2)%3
		basis[j] = a[k][0]*a[h][1] - a[h][0]*a[k][1]
		r := max(profile[1<<k], profile[1<<h])
		if basis[j] != 0 {
			r = 2
		}
		profile[7^(1<<j)] = r
		profile[7] = max(profile[7], r)
	}
	if profile[7] == 1 {
		for j := range 3 {
			basis[j] = a[j][pivot]
		}
	}
	return profile, basis
}

func weightedRank(a, b tiny, w [3]int) int {
	var p, q, r, s int
	for i, d := range w {
		p += d * a[i][0] * b[i][0]
		q += d * a[i][0] * b[i][1]
		r += d * a[i][1] * b[i][0]
		s += d * a[i][1] * b[i][1]
	}
	if p*s != q*r {
		return 2
	}
	if p != 0 || q != 0 || r != 0 || s != 0 {
		return 1
	}
	return 0
}

func TestPositiveWeights(t *testing.T) {
	type term struct {
		cols  tiny
		basis [3]int
	}
	groups := make(map[[8]int][]term)
	for n := range 729 {
		var x tiny
		u := n
		for i := range 3 {
			for j := range 2 {
				x[i][j], u = u%3-1, u/3
			}
		}
		profile, basis := x.describe()
		groups[profile] = append(groups[profile], term{x, basis})
	}
	type trial struct {
		weight [3]int
		sample int
	}
	var tests []trial
	for limit := 1; limit <= 5; limit++ {
		for i := 0; i <= limit; i++ {
			for j := 0; j <= limit; j++ {
				for k := 0; k <= limit; k++ {
					if max(i, j, k) != limit {
						continue
					}
					w, set := [3]int{i, j, k}, 0
					for h, v := range w {
						if v != 0 {
							set |= 1 << h
						}
					}
					tests = append(tests, trial{w, set})
				}
			}
		}
	}
	var total, certified, miss1, miss4 int
	for profile, items := range groups {
		for _, a := range items {
			for _, b := range items {
				total++
				pos, neg := false, false
				for j, x := range a.basis {
					y := x * b.basis[j]
					pos, neg = pos || y > 0, neg || y < 0
				}
				want := !(pos && neg)
				first := 0
				for _, test := range tests {
					if weightedRank(a.cols, b.cols, test.weight) != profile[test.sample] {
						first = max(test.weight[0], test.weight[1], test.weight[2])
						break
					}
				}
				if want != (first == 0) {
					t.Fatalf("A=%v B^T=%v expected certificate %v, first failure %d", a.cols, b.cols, want, first)
				}
				if want {
					certified++
				}
				if first > 1 {
					miss1++
				}
				if first > 4 {
					miss4++
				}
			}
		}
	}
	if total != 73409 || certified != 30785 || miss1 != 23040 || miss4 != 1536 {
		t.Fatal(total, certified, miss1, miss4)
	}
}
