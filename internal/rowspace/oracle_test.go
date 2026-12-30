package rowspace

import (
	"math/bits"
	"slices"
	"testing"
)

// Independently enumerate true hyperplanes, multisets and row matches.
// An arbitrary inserted or replaced row can agree with anything. Mark it
// -1, and demand at least q-h-b surviving distinct true words. Extra
// insertion/replacement allowances can always be spent on redundant
// rows / on any survivors. The absent words can be assigned to replaced
// rows before their replacement.
type profile [4]int

func possibleTables(r, h, n, b, u int) [][][]int {
	q := 1 << r
	free := min(n, min(u, n-(q-h))+b)
	var spaces [][][]int
	for normal := 1; normal < 2*q; normal++ {
		for offset := 0; offset < 2; offset++ {
			var words []int
			for x := range 2 * q {
				if bits.OnesCount(uint(x&normal))%2 == offset {
					words = append(words, x)
				}
			}
			var tables [][]int
			buf := make([]int, n)
			for i := range free {
				buf[i] = -1
			}
			var choose func(int, int, int)
			choose = func(i, j, d int) {
				if d+min(n-i, q-j) < q-h-b {
					return
				}
				if i == n {
					tables = append(tables, slices.Clone(buf))
					return
				}
				for l := j; l < q; l++ {
					buf[i] = words[l]
					next := d
					if i == free || buf[i] != buf[i-1] {
						next++
					}
					choose(i+1, l, next)
				}
			}
			choose(free, 0, 0)
			spaces = append(spaces, tables)
		}
	}
	return spaces
}

func differences(r, h, n, b, u, limit int) map[profile]bool {
	spaces := possibleTables(r, h, n, b, u)
	out := map[profile]bool{}
	for a, left := range spaces {
		for _, right := range spaces[:a] {
			for _, x := range left {
				for _, y := range right {
					var walk func(int, int, int, profile)
					walk = func(i, used, cost int, d profile) {
						if i == n {
							slices.Sort(d[:])
							out[d] = true
							return
						}
						for j, v := range y {
							if used&(1<<j) != 0 || j > 0 && v == y[j-1] && used&(1<<(j-1)) == 0 {
								continue
							}
							mask := 0
							if x[i] >= 0 && v >= 0 {
								mask = x[i] ^ v
							}
							c := cost + bits.OnesCount(uint(mask))
							if c > limit {
								continue
							}
							p := d
							for a := mask; a != 0; a &= a - 1 {
								p[bits.TrailingZeros(uint(a))]++
							}
							walk(i+1, used|(1<<j), c, p)
						}
					}
					walk(0, 0, 0, profile{})
				}
			}
		}
	}
	return out
}

func TestAgainstAllMatches(t *testing.T) {
	trials := [][5]int{
		{1, 0, 2, 0, 0}, {1, 0, 3, 0, 0}, {2, 0, 4, 0, 0}, {2, 0, 5, 0, 0},
		{2, 1, 3, 0, 0}, {2, 1, 4, 0, 0}, {2, 1, 5, 0, 0},
		{3, 0, 8, 0, 0}, {3, 0, 9, 0, 0},
		{2, 0, 5, 0, 1}, {2, 1, 4, 0, 1}, {2, 1, 5, 0, 2},
		{2, 0, 4, 1, 0}, {2, 1, 4, 1, 1}, {2, 0, 5, 1, 1},
	}
	total := 0
	for _, trial := range trials {
		r, h, n, b, u := trial[0], trial[1], trial[2], trial[3], trial[4]
		m := 1 << (r - 1)
		stop := n * (r + 1)
		if r == 3 && n == 9 {
			stop = m + 1
		}
		profiles := differences(r, h, n, b, u, stop)
		// Try every budget vector, modulo a permutation of the columns.
		// Any per-column difference <= 2t+e can be erased or split between
		// two observed flips. These cases also work with erasures only.
		cols := make([]Column, r+1)
		var visit func(int, int, int, profile)
		visit = func(i, low, sum int, c profile) {
			if i < len(cols) {
				for z := low; z <= m+1; z++ {
					c[4-len(cols)+i] = z
					cols[i] = Column{Erased: z}
					visit(i+1, z, sum+z, c)
				}
				return
			}
			witness := false
			for p := range profiles {
				ok := true
				for j, x := range p {
					if x > c[j] {
						ok = false
						break
					}
				}
				if ok {
					witness = true
					break
				}
			}
			// An omitted larger match is harmless if a witness already
			// exists. Otherwise the search must cover the entire budget.
			if !witness && stop != n*(r+1) && sum > stop {
				t.Fatal("unsafe cutoff", trial, c)
			}
			for _, split := range []bool{false, true} {
				mixed := slices.Clone(cols)
				if split {
					for j, z := range mixed {
						mixed[j] = Column{z.Erased / 2, z.Erased % 2}
					}
				}
				mode, err := (Bounds{r, h, b, u, mixed}).Class(n)
				if err != nil || witness != (mode == None) {
					t.Fatalf("%v %v mode %d err %v witness %t", trial, mixed, mode, err, witness)
				}
			}
			total++
		}
		visit(0, 0, 0, profile{})
	}
	if total != 484 {
		t.Fatal(total)
	}
	t.Log(total, "budget profiles, two error splits each")
}
