package main

import "testing"

// Enumerate the original p,H,L, including mixed low signs, outside the
// binary reduction. Compare ordinary pairs, without scalar packing.
func bruteReferenceColumn(x []int8, m, k, j, q int) [2][2]int {
	a := (m + q - 1) / q
	offset := make([]int, a+q)
	best := [2][2]int{{1 << 30, 0}, {1 << 30, 0}}
	for p := range 2 {
		var visit func(int, int)
		visit = func(pos, w int) {
			if pos < len(offset) {
				for v := -1; v <= 1; v++ {
					offset[pos] = v
					if v == 0 {
						visit(pos+1, w)
					} else {
						visit(pos+1, w+1)
					}
				}
				return
			}
			e := 0
			for row := range m {
				diff := int(x[row*k+j]) - p - offset[row/q] - offset[a+row%q]
				if diff < 0 {
					diff = -diff
				}
				e += diff
			}
			for mode, c := range [2]int{3, 11} {
				units := w + c*e
				if prev := best[mode]; units < prev[0] || (units == prev[0] && e < prev[1]) {
					best[mode] = [2]int{units, e}
				}
			}
		}
		visit(0, p)
	}
	return best
}

func checkReferenceColumn(t *testing.T, word string, q int, work *referenceWork) {
	t.Helper()
	const k = 4
	m := len(word)
	j := (m + q) % k
	x := make([]int8, k*m)
	for i := range m {
		for col := range k {
			x[i*k+col] = int8((i + col) & 1)
		}
		x[i*k+j] = int8(word[i] - '0')
	}
	want := bruteReferenceColumn(x, m, k, j, q)
	for mode, c := range [2]int{3, 11} {
		got, err := referenceColumn(x, m, k, j, q, c)
		if [2]int{got, err} != want[mode] {
			t.Fatalf("word=%s q=%d c=%d got=(%d,%d), want=%v", word, q, c, got, err, want[mode])
		}
		// Exercise the general network even on both two-position shortcuts.
		d := int64(3*m + 1)
		net := work.column(x, m, k, j, q, d, int64(c)*d+1)
		if [2]int{int(net / d), int(net % d)} != want[mode] {
			t.Fatalf("network word=%s q=%d c=%d got=(%d,%d), want=%v",
				word, q, c, net/d, net%d, want[mode])
		}
	}
}

func TestReferenceSmall(t *testing.T) {
	var work referenceWork
	for m := 3; m <= 7; m++ {
		word := make([]byte, m)
		for mask := 0; mask < 1<<m; mask++ {
			for i := range m {
				word[i] = '0' + byte((mask>>i)&1)
			}
			for q := 2; q < m; q++ {
				checkReferenceColumn(t, string(word), q, &work)
			}
		}
	}
	for _, tc := range []struct {
		word string
		q    int
	}{
		{"1111001000", 3}, // mixed high signs and a one-cell tail
		{"011100100", 3},  // a coefficient of two on a true zero
		{"100011011", 3},  // a negative coefficient on a true one
		{"1100110000110011", 4},
		{"0011010111110010", 4},
		{"01010101001", 4},
	} {
		checkReferenceColumn(t, tc.word, tc.q, &work)
	}
}

// A unit change in a binary word changes min(#ones,1+#zeros) by at most
// one. Restricting any solution to the first complete row therefore proves
// this value a lower bound on W+E. Repeating that row attains it with E=0.
func TestReferenceWide(t *testing.T) {
	const m = 12960
	x := make([]int8, m)
	var work referenceWork
	for _, q := range []int{m - 1, m/2 + 37, m/2 - 1, 137} {
		ones := 0
		for i := range x {
			x[i] = int8(((i % q) * 37 % 103) & 1)
			if i < q {
				ones += int(x[i])
			}
		}
		want := min(ones, 1+q-ones)
		for _, c := range []int{3, 11} {
			got, err := referenceColumn(x, m, 1, 0, q, c)
			if got != want || err != 0 {
				t.Fatalf("wide q=%d c=%d got=(%d,%d), want=(%d,0)", q, c, got, err, want)
			}
			d := int64(3*m + 1)
			if net := work.column(x, m, 1, 0, q, d, int64(c)*d+1); net != int64(want)*d {
				t.Fatalf("wide network q=%d c=%d got=(%d,%d), want=(%d,0)", q, c, net/d, net%d, want)
			}
		}
	}
}

// Check the implicit-terminal solver separately on symmetric graphs with
// nonuniform capacities, disconnected components and unbalanced totals.
func TestReferenceNetwork(t *testing.T) {
	state := uint32(1)
	random := func(n int) int {
		state = state*1664525 + 1013904223
		return int(state>>16) % n
	}
	for n := 1; n <= 9; n++ {
		for trial := range 24 {
			var slope [9]int64
			var edges [9][9]int64
			g := referenceWork{
				vertex: make([]referenceVertex, n),
				bucket: make([]int, n),
				queue:  make([]int, n),
			}
			for i := range n {
				slope[i] = int64(random(31) - 15)
				g.vertex[i] = referenceVertex{first: -1, excess: -slope[i]}
				for j := range i {
					if random(3) != 0 {
						edges[i][j] = int64(random(13) + 1)
						g.connect(i, j, edges[i][j])
					}
				}
			}
			best := referenceInfinity
			for mask := 0; mask < 1<<n; mask++ {
				var cost int64
				for i := range n {
					if mask>>i&1 != 0 {
						cost += slope[i]
					}
					for j := range i {
						if (mask>>i^mask>>j)&1 != 0 {
							cost += edges[i][j]
						}
					}
				}
				best = min(best, cost)
			}
			if got := g.minimum(0); got != best {
				t.Fatalf("n=%d trial=%d got=%d, want=%d", n, trial, got, best)
			}
		}
	}
}
