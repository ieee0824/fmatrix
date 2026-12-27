package main

import "testing"

// Compare two dictionaries for precisely the same set of target rows.
// Every entry is itself a subset sum. Only the operation at query time
// changes. The lower bounds use disjoint supports and the star argument.
func TestColorGraphSubtract(t *testing.T) {
	g := newColorGraph(t)
	type form [128]int8
	var words [239]form
	var used [239]bool
	var addends [376]form
	const root = 64
	seen := map[form]int{}
	for v, label := range g.label {
		addends[v][v] = 1
		for _, corrected := range []bool{false, true} {
			var w form
			for j := 64; j < 120; j++ {
				w[j] = 1
			}
			if v < 64 {
				w[v] = 1
			} else {
				w[v] = 0
			}
			mask := g.label[root]
			if corrected {
				mask = label
			}
			for c := 0; c < 8; c++ {
				w[120+c] = int8((mask >> c) & 1)
			}
			addr := colorGraphAddress(v, corrected)
			if used[addr] && (v != root || words[addr] != w) {
				t.Fatal("overwritten address", v, addr)
			}
			if other, ok := seen[w]; ok && other != addr {
				t.Fatal("redundant entry", addr, other)
			}
			seen[w] = addr
			words[addr], used[addr] = w, true
		}
	}
	if len(seen) != 239 {
		t.Fatal("dictionary length", len(seen))
	}
	maxTerms := 0
	for _, w := range words {
		terms := 0
		for _, v := range w {
			if v < 0 || v > 1 {
				t.Fatal("not binary", v)
			}
			terms += int(v)
		}
		maxTerms = max(maxTerms, terms)
	}
	if maxTerms != 61 {
		t.Fatal("largest subset", maxTerms)
	}
	var covered [120][120]bool
	var pair [128][128]bool
	next := 120
	for _, e := range g.rows {
		l, r := e.left, e.right
		marked := e.color >= 0
		x, y := words[colorGraphAddress(l, marked)], words[colorGraphAddress(r, marked)]
		if marked {
			for _, p := range [][2]int{{l, r}, {l, e.color}, {r, e.color}} {
				if pair[p[0]][p[1]] {
					t.Fatal("two coloured rows share a pair", p)
				}
				pair[p[0]][p[1]] = true
			}
			covered[l][r] = true
			addends[next][l], addends[next][e.color] = 1, 1
			l = next
			next++
		}
		for j := range x {
			want := int8(0)
			if j == e.left || j == e.right || j == e.color {
				want = 1
			}
			if x[j]-y[j] != want || addends[l][j]+addends[r][j] != want {
				t.Fatal(e, j)
			}
		}
	}
	sums := map[form]bool{}
	for _, x := range addends {
		sums[x] = true
	}
	if next != 376 || len(sums) != 376 {
		t.Fatal("nonnegative entries", next, len(sums))
	}
	// Number of ordinary pairs outside all three-element supports.
	var clean [120]int
	for i := 0; i < 64; i++ {
		for j := 64; j < 120; j++ {
			if !covered[i][j] {
				clean[i]++
				clean[j]++
			}
		}
	}
	for i, n := range clean {
		if i < 64 && n != 52 || i >= 64 && n < 59 {
			t.Fatal(i, n)
		}
	}
	t.Log("same", len(g.rows), "rows in 128 coordinates, binary words, minus", len(seen), "plus", len(sums))
}
