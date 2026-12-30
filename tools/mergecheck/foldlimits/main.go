// Command foldlimits checks when merging identical columns helps a
// data-dependent sum tree. It has no package or data dependencies.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
)

// Each slice is one column. All matrices in the large comparison are
// dense and positive on the left. Right operands may have either sign.
type columns [][]int64

type work struct {
	products, adds, fold, neg, adjust int
	edges, cancelled                  int
}

func (w work) operations() int {
	return w.products + w.adds + w.fold + w.neg + w.adjust
}

func (w *work) add(v work) {
	w.products += v.products
	w.adds += v.adds
	w.fold += v.fold
	w.neg += v.neg
	w.adjust += v.adjust
	w.edges += v.edges
	w.cancelled += v.cancelled
}

func dense(a, x columns) columns {
	y := make(columns, len(x))
	for t, v := range x {
		y[t] = make([]int64, len(a[0]))
		for j, z := range v {
			for i, c := range a[j] {
				y[t][i] += c * z
			}
		}
	}
	return y
}

func equal(got, want []int64, method string, t int) error {
	for i := range want {
		if got[i] != want[i] {
			return fmt.Errorf("%s at (%d,%d): got %d, want %d", method, i, t, got[i], want[i])
		}
	}
	return nil
}

// A table exhaustively evaluates each distinct expression, including
// dormant ones. Counters describe the work of nonzero propagation,
// not the execution time or memory of this reference implementation.
type table struct {
	id    []int
	value columns
}

func balanced(a, x columns, want columns, method string) ([]work, error) {
	m := len(a[0])
	count := make([]work, len(x))
	var visit func(int, int) table
	visit = func(lo, hi int) table {
		id := make([]int, m)
		value := make(columns, len(x))
		if hi-lo == 1 {
			var index [8]int
			var scalar []int64
			for i, c := range a[lo] {
				if index[c] == 0 {
					scalar = append(scalar, c)
					index[c] = len(scalar)
				}
				id[i] = index[c] - 1
			}
			for t, v := range x {
				value[t] = make([]int64, len(scalar))
				for k, c := range scalar {
					if c != 1 && v[lo] != 0 {
						count[t].products++
					}
					value[t][k] = c * v[lo]
				}
			}
			return table{id, value}
		}
		mid := (lo + hi) / 2
		l, r := visit(lo, mid), visit(mid, hi)
		index := make(map[int]int)
		var pairs [][2]int
		for i := range id {
			u, v := l.id[i], r.id[i]
			key := u*m + v
			if index[key] == 0 {
				pairs = append(pairs, [2]int{u, v})
				index[key] = len(pairs)
			}
			id[i] = index[key] - 1
		}
		for t := range x {
			value[t] = make([]int64, len(pairs))
			for k, pair := range pairs {
				u, v := l.value[t][pair[0]], r.value[t][pair[1]]
				value[t][k] = u + v
				if u != 0 {
					count[t].edges++
				}
				if v != 0 {
					count[t].edges++
				}
				if u != 0 && v != 0 {
					count[t].adds++
					if u+v == 0 {
						count[t].cancelled++
					}
				}
			}
		}
		return table{id, value}
	}
	root := visit(0, len(a))
	out := make([]int64, m)
	for t := range x {
		for i, k := range root.id {
			out[i] = root.value[t][k]
		}
		if err := equal(out, want[t], method, t); err != nil {
			return nil, err
		}
	}
	return count, nil
}

type order struct {
	a, x columns
}

// Discover the classes from actual column bytes. Each class in these
// families has two members. Use input order to break all ties.
func twoOrders(a, x columns) ([2]order, error) {
	var out [2]order
	id := make(map[string]int)
	group := make([]int, len(a))
	var last, sizes []int
	key := make([]byte, len(a[0]))
	for j, col := range a {
		for i, v := range col {
			if v < 1 || v > 7 {
				return out, fmt.Errorf("unexpected left coefficient %d", v)
			}
			key[i] = byte(v)
		}
		k, ok := id[string(key)]
		if !ok {
			k = len(id)
			id[string(key)] = k
			out[0].a = append(out[0].a, col)
			last = append(last, 0)
			sizes = append(sizes, 0)
		}
		group[j], last[k] = k, j
		sizes[k]++
	}
	for k, size := range sizes {
		if size != 2 {
			return out, fmt.Errorf("class %d has %d columns, want 2", k, size)
		}
	}
	var permutation []int
	for j, k := range group {
		if last[k] == j {
			permutation = append(permutation, k)
			out[1].a = append(out[1].a, a[j])
		}
	}
	for _, v := range x {
		y := make([]int64, len(id))
		for j, k := range group {
			y[k] += v[j]
		}
		z := make([]int64, len(y))
		for j, k := range permutation {
			z[j] = y[k]
		}
		out[0].x = append(out[0].x, y)
		out[1].x = append(out[1].x, z)
	}
	return out, nil
}

func sum(counts []work) work {
	var total work
	for _, w := range counts {
		total.add(w)
	}
	return total
}

func nonzero(x columns) int {
	n := 0
	for _, v := range x {
		for _, z := range v {
			if z != 0 {
				n++
			}
		}
	}
	return n
}

func emit(w *csv.Writer, row ...any) error {
	record := make([]string, len(row))
	for i, x := range row {
		record[i] = fmt.Sprint(x)
	}
	return w.Write(record)
}

func compare(w *csv.Writer, family string, size, pulse int, a, x columns) error {
	m, d, width := len(a[0]), len(a), len(x)
	if nonzero(x) != width*d {
		return fmt.Errorf("right input contains a zero")
	}
	orders, err := twoOrders(a, x)
	if err != nil {
		return err
	}
	q := len(orders[0].a)
	rank := rank2(orders[0].a)
	if rank != m {
		return fmt.Errorf("row rank modulo 2 is %d, want %d", rank, m)
	}
	want := dense(a, x)
	for t, v := range want {
		for i, z := range v {
			if z != int64(pulse)*a[0][i] {
				return fmt.Errorf("dense product at (%d,%d) violated generating identity", i, t)
			}
		}
	}
	live := nonzero(orders[0].x)
	expect := q * width
	if family == "copies" {
		expect = pulse * width
	}
	if live != expect {
		return fmt.Errorf("after fold got %d nonzero entries, want %d", live, expect)
	}
	nz := nonzero(want)
	report := func(method string, s work) error {
		return emit(w, family, size, pulse, m, d, q, rank, width, width*m, nz, live, method,
			s.products, s.adds, s.fold, s.neg, s.adjust, s.operations(), s.edges, s.cancelled)
	}
	if err := report("dense", work{products: m * d * width, adds: m * (d - 1) * width}); err != nil {
		return err
	}
	raw, err := balanced(a, x, want, "raw")
	if err != nil {
		return err
	}
	if err := report("raw", sum(raw)); err != nil {
		return err
	}
	var counts [2][]work
	for i, name := range []string{"first", "last"} {
		counts[i], err = balanced(orders[i].a, orders[i].x, want, name)
		if err != nil {
			return err
		}
		for j := range counts[i] {
			counts[i][j].fold = d - q
		}
		if err := report(name, sum(counts[i])); err != nil {
			return err
		}
	}
	if family == "copies" {
		var s work
		for t, v := range orders[0].x {
			j := -1
			var z int64
			for i, u := range v {
				if u != 0 {
					j, z = i, u
				}
			}
			if err := scatter(orders[0].a, j, z, want[t], t, &s); err != nil {
				return err
			}
			s.fold += d - q
		}
		return report("direct", s)
	}
	selected, corrected, err := choose(orders, counts, want)
	if err != nil {
		return err
	}
	if err := report("selected", selected); err != nil {
		return err
	}
	return report("corrected", corrected)
}

func examples(w *csv.Writer, maxSide int) error {
	if err := emit(w, "family", "side", "pulse", "m", "d", "classes", "rank_mod2", "width",
		"checked_cells", "nonzero_out", "nonzero_folded", "method", "products", "adds",
		"fold_adds", "selector_negations", "corrections", "operations", "edges", "cancelled"); err != nil {
		return err
	}
	for side := 4; side <= maxSide; side *= 2 {
		for _, pulse := range []int{0, 1} {
			for _, family := range []string{"torus", "copies"} {
				var a, x columns
				if family == "torus" {
					a, x = torus(side, pulse)
				} else {
					a, x = copies(side*side/2, pulse)
				}
				if err := compare(w, family, side, pulse, a, x); err != nil {
					return fmt.Errorf("%s side %d pulse %d: %w", family, side, pulse, err)
				}
			}
		}
	}
	return nil
}

func run(out io.Writer, suite string, maxSide int) error {
	if maxSide != 4 && maxSide != 8 && maxSide != 16 && maxSide != 32 {
		return fmt.Errorf("choose -max=4,8,16,32")
	}
	w := csv.NewWriter(out)
	var err error
	switch suite {
	case "examples":
		err = examples(w, maxSide)
	case "trees", "witness":
		err = small(w, suite == "witness")
	case "clade":
		err = clade(w)
	default:
		return fmt.Errorf("choose -suite=examples,trees,witness,clade")
	}
	if err != nil {
		return err
	}
	w.Flush()
	return w.Error()
}

func main() {
	suite := flag.String("suite", "examples", "examples, trees, witness or clade")
	maxSide := flag.Int("max", 16, "largest square-grid side for examples: 4, 8, 16 or 32")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(os.Stdout, *suite, *maxSide); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
