package rowsum

import (
	"math/bits"
	"testing"
)

func separate(a relation) circuit {
	c := start(a.rows, a.cols)
	for _, v := range a.edges {
		c.out[v.row] = c.add(c.out[v.row], id(1+v.col))
	}
	return c
}

func TestLibraryProof(t *testing.T) {
	oracle := allFour()
	var exact int
	for v := range 1 << 16 {
		r := []int{v & 15, v >> 4 & 15, v >> 8 & 15, v >> 12}
		a := fromMasks(r, 4)
		want := oracle.cost(r)
		for _, b := range []int64{1, 1 << 18} {
			left := b
			c := extras(a, separate(a), false, &left)
			checkCircuit(t, c, 4, r, want)
			if left < 0 {
				t.Fatal(v, b, left)
			}
			if b > 1 {
				if c.lower != want || len(c.sums) != want {
					t.Fatal(r, c, want)
				}
				exact++
			}
		}
	}
	t.Log("exact", exact)
}

func letterMasks(rs ...string) []int {
	out := make([]int, len(rs))
	for y, r := range rs {
		for _, v := range r {
			out[y] |= 1 << (v - 'a')
		}
	}
	return out
}

// A rank oracle for up to 64 nonzeros, independent of the code for
// the four-by-four suite. Only a star on each row intersection is needed.
func cellRank(a relation) int {
	if len(a.edges) > 64 {
		panic("test graph")
	}
	id := make(map[edge]uint64)
	for i, e := range a.edges {
		id[e] = 1 << i
	}
	var pivots [64]uint64
	rank := 0
	for i := range a.rows {
		for j := range i {
			var first uint64
			for x := range a.cols {
				u, v := id[edge{i, x}], id[edge{j, x}]
				if u == 0 || v == 0 {
					continue
				}
				if first == 0 {
					first = u | v
					continue
				}
				p := first | u | v
				for p != 0 {
					h := bits.TrailingZeros64(p)
					if pivots[h] == 0 {
						pivots[h] = p
						rank++
						break
					}
					p ^= pivots[h]
				}
			}
		}
	}
	return rank
}

// Removing only cells outside all induced dominoes can create a new
// domino. Even the number of additions can increase after a deletion.
func TestUnsafeCellDeletion(t *testing.T) {
	r := letterMasks("abcdefg", "abcdef", "fghi", "abchi", "abch", "abcde", "abj", "aj", "dej", "dj")
	bad, _, _ := affected(fromMasks(r, 10))
	for i, x := range r {
		if i == 5 {
			x &^= 4
		}
		if x != bad[i] {
			t.Fatal(i, r, bad)
		}
	}
	for i, rows := range [][]int{r, bad} {
		a := fromMasks(rows, 10)
		for _, rev := range []bool{false, true} {
			left := int64(1 << 25)
			c := extras(a, separate(a), rev, &left)
			want := 15 + i
			checkCircuit(t, c, 10, rows, want)
			if c.lower != want || len(c.sums) != want || cellRank(a) != 20-i || len(a.edges) != 41-i {
				t.Fatal(rows, c, want, left, rev)
			}
			t.Log("transposed", rev, "edges", len(a.edges), "rank", cellRank(a), "optimum", want, "splits", (1<<25)-left)
		}
	}
}
