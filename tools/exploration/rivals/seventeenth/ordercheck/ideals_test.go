package main

import (
	"math/bits"
	"os"
	"testing"
)

// A cell (i,j) stands for the high difference in T_(i+j,i).
// Ordered bit masks and the Pascal recursion independently generate
// the target words. Complementation reverses their order.
type idealCell struct {
	i, j, price int
	below       uint
	children    [2]int // -1 for a one-row child
	word        []byte
}

func idealCells(t *testing.T, b int) []idealCell {
	var cells []idealCell
	var id [5][5]int
	index := func(i, j int) int {
		if i == 0 || j == 0 {
			return -1
		}
		return id[min(i, j)][max(i, j)] - 1
	}
	for j := 1; j <= b; j++ {
		for i := 1; i <= j; i++ {
			n := i + j
			v := idealCell{i: i, j: j, price: coverChoose(n-2, i-1), children: [2]int{index(i, j-1), index(i-1, j)}}
			if i == j {
				v.price = coverChoose(n-1, i-1)
			}
			for k, p := range cells {
				if p.i <= i && p.j <= j {
					v.below |= 1 << k
				}
			}
			id[i][j] = 1 + len(cells)
			var last uint64
			for _, r := range grMasks(n, i) {
				if last != 0 {
					h := bits.Len64(r ^ last)
					a := bits.OnesCount64(r &^ last)
					c := index(a, h-a)
					if c < 0 {
						t.Fatal("unidentified difference")
					}
					v.word = append(v.word, byte(c))
				}
				last = r
			}
			if len(v.word) != coverChoose(n, i)-1 {
				t.Fatal("missing symbol")
			}
			var expected []byte
			for w, k := range v.children {
				if w == 1 {
					expected = append(expected, byte(len(cells)))
				}
				if k < 0 {
					continue
				}
				raw := cells[k].word
				if i == j && w == 0 {
					for m := len(raw) - 1; m >= 0; m-- {
						expected = append(expected, raw[m])
					}
				} else {
					expected = append(expected, raw...)
				}
			}
			if string(expected) != string(v.word) {
				t.Fatal("Pascal disagreement", i, j)
			}
			cells = append(cells, v)
		}
	}
	return cells
}

// Match a maximal prefix of differences in either direction, then
// cut at the next unavailable difference. Extending a legal first
// interval cannot increase the number needed for the remaining suffix.
func idealCuts(word, table []byte) int {
	cuts := 0
	for pos := 0; pos < len(word); {
		largest := 0
		for j, c := range table {
			if c != word[pos] {
				continue
			}
			for step := -1; step <= 1; step += 2 {
				m := 1
				for k := j + step; k >= 0 && k < len(table) && pos+m < len(word) && word[pos+m] == table[k]; k += step {
					m++
				}
				largest = max(largest, m)
			}
		}
		pos += largest
		if pos < len(word) {
			cuts++
			pos++
		}
	}
	return cuts
}

// Check all six-letter tables through length six. Full mode also
// tries ten letters, with the same length limit. The simultaneous
// comparison is a finite test of a conjecture, not used as a lemma.
func TestIdealTables(t *testing.T) {
	end := 3
	if os.Getenv("FMATRIX_ORDER") == "full" {
		end = 4
	}
	for b := 3; b <= end; b++ {
		v := idealCells(t, b)
		type bill struct {
			width int
			cuts  [10]int
		}
		var plans []bill
		for mask := uint(0); mask < 1<<len(v); mask++ {
			c := bill{width: 1}
			valid := true
			for i, y := range v {
				if mask>>i&1 != 0 {
					if y.below&^mask != 0 {
						valid = false
						break
					}
					c.width += y.price
				}
				for _, d := range y.word {
					if mask>>d&1 == 0 {
						c.cuts[i]++
					}
				}
			}
			if valid {
				plans = append(plans, c)
			}
		}
		if len(plans) != 1<<b {
			t.Fatal("triangular ideals", len(plans))
		}
		words, strict := 0, 0
		var visit func([]byte)
		visit = func(table []byte) {
			words++
			width := len(table) + 1
			var cost [10]int
			var complete uint
			for i, y := range v {
				cost[i] = idealCuts(y.word, table)
				diff := cost[i]
				for _, child := range y.children {
					if child >= 0 {
						diff -= cost[child]
					}
				}
				if diff < 0 || diff > 1 {
					t.Fatal("one cut recurrence", table, i)
				}
				if cost[i] == 0 {
					complete |= 1 << i
				}
				var saved uint
				for _, letter := range y.word {
					saved |= 1 << letter
				}
				base, step := 1, 1<<30
				for j, u := range v {
					if saved>>j&1 == 0 {
						continue
					}
					if complete>>j&1 != 0 {
						base += u.price
					} else if u.below&^complete == 0 {
						step = min(step, u.price)
					}
				}
				if width < base {
					t.Fatal("cost of exact subwords", table, i)
				}
				cuts := 0
				for _, letter := range y.word {
					if complete>>letter&1 == 0 {
						cuts++
					}
				}
				if cost[i] < cuts {
					strict++
					if width < base+step {
						t.Fatal("first improvement", table, i, base, step)
					}
				}
			}
			found := false
			for _, p := range plans {
				if p.width > width {
					continue
				}
				ok := true
				for i := range v {
					if p.cuts[i] > cost[i] {
						ok = false
						break
					}
				}
				if ok {
					found = true
					break
				}
			}
			if !found {
				t.Fatal("simultaneous domination fails", table, cost)
			}
			if len(table) < 6 {
				for i := range v {
					visit(append(table, byte(i)))
				}
			}
		}
		visit(make([]byte, 0, 6))
		if b == 3 && words != 55987 || b == 4 && words != 1111111 || strict == 0 {
			t.Fatal("coverage", b, words, strict)
		}
		t.Log("letters, physical tables, strict improvements across demands", len(v), words, strict)
	}
}
