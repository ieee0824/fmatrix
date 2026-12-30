package main

import (
	"fmt"
	"slices"
)

func dot(row, x vector, l, r int) int64 {
	var s int64
	for j := l; j < r; j++ {
		s += row[j] * x[j]
	}
	return s
}

// This reference knows no wire IDs, orientation convention, or event queues.
// Keep both signs of the same restriction in a per-split set.
func direct(rows []vector, x vector, splits []split) int {
	cost := 0
	for _, e := range splits {
		seen := make(map[vector]bool)
		for _, row := range rows {
			var v, opposite vector
			left, right := false, false
			for j := e.l; j < e.r; j++ {
				v[j], opposite[j] = row[j], -row[j]
				left = left || (j < e.t && row[j] != 0)
				right = right || (j >= e.t && row[j] != 0)
			}
			if !left || !right || seen[v] {
				continue
			}
			seen[v], seen[opposite] = true, true
			a := dot(row, x, e.l, e.t)
			b := dot(row, x, e.t, e.r)
			if a != 0 && b != 0 {
				cost += 3
			} else if a != 0 || b != 0 {
				cost++
			}
		}
	}
	return cost
}

func price(rows []vector, x vector, p parts) int {
	total := 0
	for _, splits := range p {
		total += direct(rows, x, splits)
	}
	return total
}

func trees(l, r int) []*tree {
	if l+1 == r {
		return []*tree{leaf(l)}
	}
	var out []*tree
	for t := l + 1; t < r; t++ {
		for _, a := range trees(l, t) {
			for _, b := range trees(t, r) {
				out = append(out, join(a, b))
			}
		}
	}
	return out
}

// exhaustive supplies all ordered trees only in small dimensions.
func verify(rows []vector, x vector, library, exhaustive []*tree) (result, []int) {
	d := library[0].r
	common, order, ps := decompose(library)
	got := evaluate(rows, x, d, order, ps)
	check(allowed(got.choices, ps), "illegal hybrid")
	check(got.trials <= len(ps)*got.price, "work bound")
	check(got.price == price(rows, x, got.choices), "price disagreement")
	costs := make([]int, len(ps))
	for i, p := range ps {
		costs[i] = price(rows, x, p)
		check(got.price <= costs[i], "missed whole-tree winner")
	}
	if len(exhaustive) != 0 {
		best := -1
		found := false
		for _, t := range exhaustive {
			p := divide(t, common)
			if !allowed(p, ps) {
				continue
			}
			c := price(rows, x, p)
			if best < 0 || c < best {
				best = c
			}
			same := true
			for s, local := range got.choices {
				same = same && slices.Equal(local, p[s])
			}
			found = found || same
		}
		check(found && best == got.price, "full enumeration disagrees")
	}
	return got, costs
}

func triple(j int, right bool) *tree {
	a, b, c := leaf(j), leaf(j+1), leaf(j+2)
	if right {
		return join(a, join(b, c))
	}
	return join(join(a, b), c)
}

func six() ([]*tree, []vector, vector) {
	lib := []*tree{
		join(triple(0, false), triple(3, false)),
		join(triple(0, true), triple(3, true)),
	}
	return lib, []vector{{1, 1, 1, 1, 1, 1}}, vector{1, -1, 0, 0, 1, -1}
}

// For each block, regroup its three pairs in the left or right direction.
// A third tree closes each block before adding it to the preceding prefix.
func blocks(k int, right, closeBlock bool) *tree {
	var t *tree
	for j := 0; j < 6*k; j += 6 {
		a := join(leaf(j), leaf(j+1))
		b := join(leaf(j+2), leaf(j+3))
		c := join(leaf(j+4), leaf(j+5))
		if right {
			a = join(a, b)
		} else {
			c = join(b, c)
		}
		if closeBlock {
			t = join(t, join(a, c))
		} else {
			t = join(join(t, a), c)
		}
	}
	return join(t, leaf(6*k))
}

func example(b, k int) ([]vector, vector) {
	d, m := 6*k+1, 1<<b
	check(d <= maxColumns, "example too large")
	rows := make([]vector, m+d)
	for i := 0; i < m; i++ {
		for j := 0; j < 6*k; j++ {
			rows[i][j] = 1 + int64((i>>(j/6%b))&1)
		}
		rows[i][d-1] = 1
	}
	for j := 0; j < d; j++ {
		rows[m+j][j] = 1
	}
	var x vector
	x[d-1] = 1
	return rows, x
}

var phase = [3][6]int64{
	{1, -1, 1, -1, 1, -1},
	{1, -1, 1, 1, -1, -1},
	{1, 1, -1, -1, 1, -1},
}

func alternating() ([]*tree, []vector, vector) {
	const k = 6
	rows, x := example(3, k)
	for j := 0; j < k; j++ {
		copy(x[6*j:], phase[1+j%2][:])
	}
	return []*tree{blocks(k, false, false), blocks(k, true, false)}, rows, x
}

func main() {
	fmt.Println("case,rows,columns,left,right,hybrid,race_ticks,delayed_ticks,active_bundles,closed")
	lib, rows, x := six()
	r, c := verify(rows, x, lib, trees(0, 6))
	fmt.Printf("six,%d,6,%d,%d,%d,%d,%d,%d,\n", len(rows), c[0], c[1], r.price, r.trials, r.pruned, r.bundles)
	lib, rows, x = alternating()
	r, c = verify(rows, x, lib, nil)
	t := blocks(6, false, true)
	closed := price(rows, x, divide(t, nil))
	fmt.Printf("alternating,%d,37,%d,%d,%d,%d,%d,%d,%d\n", len(rows), c[0], c[1], r.price, r.trials, r.pruned, r.bundles, closed)
}
