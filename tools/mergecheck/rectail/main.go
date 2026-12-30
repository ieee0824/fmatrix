// Command rectail recovers a common order and signed column scales from
// dense integer matrices, applies a suffix-sum circuit, and checks every
// coefficient and result against independent dense integer arithmetic.
//
//	go run ./tools/mergecheck/rectail -n 96 -rhs 4
//	go run ./tools/mergecheck/rectail -n 48 -damage 2 -basis
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"strings"
)

const defaults = "direct,physical,ordered,sign,column,row-column,pairs,five,all"

type query struct {
	x []int64
	y []big.Int
}

func denseExact(a matrix, x []int64) []big.Int {
	out := make([]big.Int, a.rows)
	var l, r, prod big.Int
	for i := range a.rows {
		for j := range a.cols {
			prod.Mul(l.SetInt64(a.at(i, j)), r.SetInt64(x[j]))
			out[i].Add(&out[i], &prod)
		}
	}
	return out
}

func queries(a matrix, c config) []query {
	list := make([]query, c.rhs)
	for t := range list {
		x := make([]int64, a.cols)
		for j := range x {
			x[j] = int64((uint64(j)*29+uint64(c.seed)+uint64(t)*(7+11*uint64(j)))%47) - 23
		}
		list[t] = query{x, denseExact(a, x)}
	}
	return list
}

type audit struct {
	checked, basis, outsideInt64 int64
	sum                          string
	inlineScratch                int
}

func reduce64(v *big.Int) uint64 {
	if v.IsInt64() {
		return uint64(v.Int64())
	}
	var z, mod big.Int
	mod.Lsh(mod.SetInt64(1), 64)
	return z.Mod(v, &mod).Uint64()
}

func verify(a matrix, p *plan, plain, shared *circuit, list []query, basis bool) (audit, error) {
	var stats audit
	if err := p.certify(a); err != nil {
		return stats, err
	}
	inline := shared.inlineSingles()
	stats.inlineScratch = inline.words() - p.n
	buf, fold := make([]uint64, inline.words()), make([]uint64, a.rows)
	u, v := make([]uint64, plain.words()), make([]uint64, shared.words())
	left, right, raw := make([]uint64, a.rows), make([]uint64, a.rows), make([]uint64, a.rows)
	check := func(x []int64, want []big.Int, axis int) error {
		for j, val := range x {
			u[j], v[j], buf[j] = uint64(val), uint64(val), uint64(val)
		}
		got := p.exact(x)
		plain.apply(left, u)
		shared.apply(right, v)
		inline.apply(fold, buf)
		if axis < 0 {
			denseWord(a, raw, u)
		}
		var cell big.Int
		for i := range a.rows {
			var expected *big.Int
			if axis >= 0 {
				expected = cell.SetInt64(a.at(i, axis))
				stats.basis++
			} else {
				expected = &want[i]
				stats.checked++
				if !expected.IsInt64() {
					stats.outsideInt64++
				}
			}
			r := reduce64(expected)
			if got[i].Cmp(expected) != 0 || left[i] != r || right[i] != r || fold[i] != r || axis < 0 && raw[i] != r {
				return fmt.Errorf("row %d, axis %d: exact %s, want %s, plain %d, shared %d, inline %d, want word %d",
					i, axis, &got[i], expected, left[i], right[i], fold[i], r)
			}
		}
		return nil
	}
	var sum big.Int
	for t, q := range list {
		if err := check(q.x, q.y, -1); err != nil {
			return stats, fmt.Errorf("rhs %d: %w", t, err)
		}
		for i := range q.y {
			sum.Add(&sum, &q.y[i])
		}
	}
	stats.sum = sum.String()
	if basis {
		x := make([]int64, a.cols)
		for j := range a.cols {
			x[j] = 1
			if err := check(x, nil, j); err != nil {
				return stats, err
			}
			x[j] = 0
		}
	}
	return stats, nil
}

var header = []string{
	"family", "n", "d", "damage", "seed", "rhs", "method",
	"jumps", "residues", "terms", "mul", "add", "ops", "shared_mul", "shared_add", "shared_ops",
	"scratch", "shared_scratch", "inline_scratch", "shared_products", "shared_refs",
	"order_compares", "sign_tests", "pairs", "plane_key_compares", "plane_dots",
	"ratios", "ratio_products", "lcms", "primitive_gcds", "quot_rem", "differences", "vote_reads", "radix_moves",
	"certified", "checked", "basis_checked", "outside_int64", "sum_all",
}

func row(w *csv.Writer, values ...any) error {
	if len(values) != len(header) {
		return fmt.Errorf("got %d CSV fields, expected %d", len(values), len(header))
	}
	fields := make([]string, len(values))
	for j, v := range values {
		fields[j] = fmt.Sprint(v)
	}
	return w.Write(fields)
}

func run(output io.Writer, c config, methods []string, basis bool) error {
	if c.rhs < 1 || c.rhs > 4096 {
		return fmt.Errorf("rhs must be in 1..4096")
	}
	a, err := sample(c)
	if err != nil {
		return err
	}
	list := queries(a, c)
	w := csv.NewWriter(output)
	if err = w.Write(header); err != nil {
		return err
	}
	for _, method := range methods {
		p, h, err := prepare(a, c.d, c.damage, method)
		if err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		plain, shared := p.compile(false), p.compile(true)
		val, err := verify(a, p, plain, shared, list, basis)
		if err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		o, s := plain.ops, shared.ops
		if err = row(w, c.family, c.n, c.d, c.damage, c.seed, c.rhs, method,
			p.jumps, p.extras, len(p.terms), o.mul, o.add, o.mul+o.add, s.mul, s.add, s.mul+s.add,
			plain.words()-p.n, shared.words()-p.n, val.inlineScratch, len(shared.products), len(shared.refs),
			h.comparisons, h.signs, h.pairs, h.planeKeys, h.dotTests,
			h.ratios, h.ratProducts, h.lcms, h.primitiveGCDs, h.divisions, h.differences, h.voteReads, h.radixMoves,
			len(a.cells), val.checked, val.basis, val.outsideInt64, val.sum); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func main() {
	var c config
	flag.IntVar(&c.n, "n", 96, "square matrix size")
	flag.IntVar(&c.d, "d", 3, "jump bound per boundary before damage")
	flag.IntVar(&c.damage, "damage", 0, "number of altered entries in each column")
	flag.IntVar(&c.rhs, "rhs", 1, "number of independent right hand sides to check")
	flag.StringVar(&c.family, "family", "scrambled", "scrambled or sidon")
	seed := flag.Uint64("seed", 43, "uint32 seed")
	methods := flag.String("methods", defaults, "comma-separated controls and recovery methods")
	basis := flag.Bool("basis", false, "also check every unit-vector output")
	flag.Parse()
	if *seed > 1<<32-1 {
		fmt.Fprintln(os.Stderr, "seed must fit uint32")
		os.Exit(2)
	}
	c.seed = uint32(*seed)
	if err := run(os.Stdout, c, strings.Split(*methods, ","), *basis); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
