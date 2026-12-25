package scanbound

import (
	"math"
	"testing"
)

// Enumerate all cuts. For each interval try each possible initial row.
// drop[i] is how many references disappear on the step from i-1 to i.
func packedOracle(rows, drop []int, surcharge int) (int64, int64) {
	ends, any := math.MaxInt, math.MaxInt
	for cuts := 0; cuts < 1<<(len(rows)-1); cuts++ {
		e, a, l := len(rows), len(rows), 0
		for i, count := range rows {
			if i > l {
				minus, plus := drop[i], count-rows[i-1]+drop[i]
				words := minus + plus
				if minus >= 256 || plus >= 256 || (minus == 255 && plus == 255) {
					words += 2
				}
				e += words
				a += words
			}
			if i+1 < len(rows) && cuts&(1<<i) == 0 {
				continue
			}
			root := min(rows[l], count)
			e += 2 + root
			for j := l + 1; j < i; j++ {
				root = min(root, rows[j]+surcharge)
			}
			a += 2 + root
			l = i + 1
		}
		ends, any = min(ends, e), min(any, a)
	}
	return int64(ends), int64(any)
}

// The actual reference sets are prefixes {0,...,rows[i]-1}. The largest
// witness has seven rows, even at the maximum allowed reference count.
func packedWitness(p int) (rows, drop []int) {
	d := max(0, p-2)
	arm := []int{d}
	if p <= 765 {
		for delta := 255; delta < p; delta += 255 {
			arm = append(arm, d+delta)
		}
	} else {
		// Pay the extension on the second edge, away from the root.
		arm = append(arm, d+1)
	}
	arm = append(arm, d+p)
	for j := len(arm) - 1; j > 0; j-- {
		rows = append(rows, arm[j])
	}
	rows = append(rows, arm...)
	drop = make([]int, len(rows))
	for i := 1; i < len(rows); i++ {
		drop[i] = max(0, rows[i-1]-rows[i])
	}
	return rows, drop
}

func TestPackedWorstAllDegrees(t *testing.T) {
	// Accumulate the best measured witness ratio for every degree cap.
	// This tests both the attainable costs and the skipped candidates
	// between each pair of breakpoints in PackedWorst.
	for _, s := range []int{0, 1, 2, 17, 254, 255, 256, 509, 510, 511, 764, 765, 766, 32767, 32768} {
		n, d := int64(1), int64(1)
		p := 1
		for degree := 0; degree <= 65535; degree++ {
			if degree == p+max(0, p-2) {
				rows, drop := packedWitness(p)
				e, a := packedOracle(rows, drop, s)
				if e-a != int64(max(0, p-s)) {
					t.Fatalf("premium %d surcharge %d rows %v: endpoint %d unrestricted %d", p, s, rows, e, a)
				}
				if e*d > n*a {
					n, d = e, a
				}
				p++
			}
			gotN, gotD := PackedWorst(degree, s)
			if gotD <= 0 || gotN*d != gotD*n {
				t.Fatalf("degree %d surcharge %d: got %d/%d, witness %d/%d", degree, s, gotN, gotD, n, d)
			}
		}
	}
	if a, b := PackedWorst(65535, math.MaxInt); a != 1 || b != 1 {
		t.Fatal("excessive surcharge", a, b)
	}
}

func TestPackedWorstDistinctIncidences(t *testing.T) {
	// {a,c}, {}, {b,c} has no two equal column supports.
	e, a := packedOracle([]int{2, 0, 2}, []int{0, 2, 0}, 0)
	n, d := PackedWorst(2, 0)
	if e != 11 || a != 9 || n != e || d != a {
		t.Fatal(e, a, n, d)
	}
}

func TestPackedWorstAllSubsets(t *testing.T) {
	// Five rows, three disjoint blocks of references. Include cancellation,
	// mixed wide changes and the reserved 255/255 marker.
	for _, sizes := range [][3]int{{1, 1, 1}, {1, 254, 255}, {255, 255, 256}, {1, 16384, 32768}} {
		var pop [8]int
		for mask := range pop {
			for bit, size := range sizes {
				if mask&(1<<bit) != 0 {
					pop[mask] += size
				}
			}
		}
		for seq := 0; seq < 1<<15; seq++ {
			var rows, drop [5]int
			var prev, degree int
			for i := range rows {
				mask := (seq >> (3 * i)) & 7
				rows[i], drop[i] = pop[mask], pop[prev&^mask]
				degree = max(degree, rows[i])
				prev = mask
			}
			for _, s := range []int{0, 1, 17, 255} {
				e, a := packedOracle(rows[:], drop[:], s)
				n, d := PackedWorst(degree, s)
				if e < a || e*d > a*n {
					t.Fatalf("sizes %v seq %d surcharge %d: %d/%d outside [1,%d/%d]", sizes, seq, s, e, a, n, d)
				}
			}
		}
	}
}
