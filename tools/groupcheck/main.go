// Command groupcheck audits blind grouping methods and lower bounds.
// Input labels are kept outside Discover and GreedyGroups.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"fmatrix/internal/matrixcases"
	"fmatrix/orbit"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

type writer struct {
	out     *csv.Writer
	columns int
}

func newWriter(f io.Writer) *writer { return &writer{out: csv.NewWriter(f)} }

func (w *writer) row(values ...any) {
	if w.columns == 0 {
		w.columns = len(values)
	}
	if len(values) != w.columns {
		panic("missing field")
	}
	data := make([]string, len(values))
	for j, v := range values {
		data[j] = fmt.Sprint(v)
	}
	must(w.out.Write(data))
}
func (w *writer) flush() { w.out.Flush(); must(w.out.Error()) }

func main() {
	task := flag.String("study", "hidden", "hidden, matrices, or tiny")
	fixtures := flag.String("fixtures", "build/row-groups-inputs", "public fixture directory")
	set := flag.String("set", "synthetic", "synthetic or all for matrices")
	only := flag.String("case", "", "optional name in matrices")
	flag.Parse()
	if flag.NArg() != 0 {
		panic("unexpected arguments")
	}
	out := newWriter(os.Stdout)
	switch *task {
	case "hidden":
		hidden(out)
	case "tiny":
		tiny(out)
	case "matrices":
		cases := matrixcases.Orbit()
		if *set == "all" {
			more, e := matrixcases.Public(*fixtures)
			must(e)
			cases = append(cases, more...)
			cases = append(cases, matrixcases.Weights()...)
		} else if *set != "synthetic" {
			panic("unknown set")
		}
		matrices(out, cases, *only)
	default:
		panic("unknown study")
	}
	out.flush()
}

const groupLimit = 32

type product interface {
	WorkLen(int) int
	Mul([]int64, []int64, int, []int64) error
	Operations() (int, int)
	RetainedBytes() uint64
}

type audit struct {
	a    matrixcases.Matrix
	x, y [2][]int64
}

func verify(a matrixcases.Matrix) *audit {
	v := &audit{a: a}
	for j, width := range []int{1, 4} {
		v.x[j] = matrixcases.Inputs(a.K, width, 53101, false)
		v.y[j] = matrixcases.Product(a.A, v.x[j], a.M, a.K, width)
	}
	return v
}

func (v *audit) test(p product) int {
	for j, width := range []int{1, 4} {
		buf := make([]int64, p.WorkLen(width))
		y := make([]int64, v.a.M*width)
		for i := range y {
			y[i] = int64(13*i - 555)
		}
		must(p.Mul(y, v.x[j], width, buf))
		if !slices.Equal(v.y[j], y) {
			panic("wrong product: " + v.a.Name)
		}
	}
	times, adds := p.Operations()
	return times + adds
}
func (v *audit) plan(g int, lab []int, mode orbit.Search) (*orbit.Plan, int) {
	a := v.a
	p, e := orbit.CompileGroups(a.A, a.M, a.K, lab, g, orbit.Options{
		Search: mode, Objective: orbit.Arithmetic, Seed: 52101,
	})
	must(e)
	price := v.test(p)
	if price != p.Stats().Price {
		panic("cost mismatch")
	}
	return p, price
}

// Counts unordered pairs in the two partitions and their intersection.
// A match is invariant under a permutation of labels.
func overlap(m int, p, q []int) (left, right, common int64) {
	a, b := make(map[int]int64), make(map[int]int64)
	c := make(map[[2]int]int64)
	for i := range m {
		u, v := 0, 0
		if p != nil {
			u = p[i]
		}
		if q != nil {
			v = q[i]
		}
		pair := [2]int{u, v}
		left += a[u]
		right += b[v]
		common += c[pair]
		a[u]++
		b[v]++
		c[pair]++
	}
	return
}
