// Command wide checks two-sided tables, affine and column predictions,
// their joint residual outer product, and runs on both operands.
// It reports scalar operations, not execution times.
//
//	go run ./tools/mergecheck/wide -max 64 -big
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"math"
	"math/big"
	"math/bits"
	"os"
	"slices"

	"fmatrix/factorgrid"
)

// Positive entries make every partial sum monotone. Check each term
// and accumulator before converting to signed int64.
func denseChecked(a, b []int64, n int) ([]int64, int64, error) {
	for _, x := range [][]int64{a, b} {
		for _, v := range x {
			if v <= 0 {
				return nil, 0, fmt.Errorf("nonpositive generated input")
			}
		}
	}
	var peak int64
	y := make([]int64, n*n)
	for i := range n {
		for k := range n {
			for j := range n {
				p := i*n + j
				hi, lo := bits.Mul64(uint64(a[i*n+k]), uint64(b[k*n+j]))
				if hi != 0 || lo > uint64(math.MaxInt64-y[p]) {
					return nil, 0, fmt.Errorf("signed reference overflow at i=%d j=%d k=%d", i, j, k)
				}
				y[p] += int64(lo)
				peak = max(peak, y[p])
			}
		}
	}
	return y, peak, nil
}

// Traverse the dot products in a different order, with no modular
// reduction at any stage. This checks the reference rather than its cost.
func checkBig(a, b, want []int64, n int) error {
	var x, z, sum big.Int
	for j := range n {
		for i := range n {
			sum.SetInt64(0)
			for k := n - 1; k >= 0; k-- {
				x.SetInt64(a[i*n+k])
				z.SetInt64(b[k*n+j])
				sum.Add(&sum, x.Mul(&x, &z))
			}
			if !sum.IsInt64() || sum.Int64() != want[i*n+j] {
				return fmt.Errorf("big integer mismatch at i=%d j=%d", i, j)
			}
		}
	}
	return nil
}

// Each control is charged as an independent run, including any
// predictor/residual preparation it uses, even when reused here.
func record(root int, family string, seed uint32, exact bool) ([]string, error) {
	n := root * root
	a, b := matrices(root, family, seed)
	want, peak, err := denseChecked(a, b, n)
	if err != nil {
		return nil, err
	}
	if exact {
		if err := checkBig(a, b, want, n); err != nil {
			return nil, err
		}
	}
	check := func(name string, got []int64) error {
		if !slices.Equal(got, want) {
			return fmt.Errorf("%s result differs from the reference", name)
		}
		return nil
	}
	p, err := factorgrid.CompileMergeTwoSide(a, n, n, factorgrid.MergeBalanced)
	if err != nil {
		return nil, err
	}
	theory := family == "wide" && root >= 2*block
	row := []any{family, n, seed, theory, peak}
	got := make([]int64, n*n)
	for _, raw := range []bool{true, false} {
		for _, full := range []bool{true, false} {
			clear(got)
			opts := factorgrid.MergeTwoSideOptions{Raw: raw, Full: full, MaxCells: 1 << 23}
			s, err := p.Evaluate(got, b, n, opts)
			if err != nil {
				return nil, fmt.Errorf("raw=%t full=%t: %w", raw, full, err)
			}
			if err := check(fmt.Sprintf("raw=%t full=%t", raw, full), got); err != nil {
				return nil, err
			}
			if full {
				row = append(row, s.Operations())
			} else {
				row = append(row, s.SelectedOperations(), s.Operations(), s.Cells)
			}
		}
	}
	appendCost := func(count uint64, c cost) {
		row = append(row, count, c.setup, c.adds, c.muls, c.total())
	}
	r := predict(b, n)
	y, c := affine(a, r, n)
	if err := check("affine", y); err != nil {
		return nil, err
	}
	appendCost(r.nnz, c)

	l := centers(a, n)
	y, c = centered(l, b, n)
	if err := check("center", y); err != nil {
		return nil, err
	}
	appendCost(l.nnz, c)

	y, c, pairs := combined(l, r, b, n)
	if err := check("combined", y); err != nil {
		return nil, err
	}
	appendCost(pairs, c)

	y, c, nr := runs(a, b, n)
	if err := check("left runs", y); err != nil {
		return nil, err
	}
	appendCost(nr, c)
	y, c, nr = runs(transpose(b, n), transpose(a, n), n)
	if err := check("right runs", transpose(y, n)); err != nil {
		return nil, err
	}
	appendCost(nr, c)

	// This extra control gets a particular local basis shape as a
	// prior. Test it against the original input, then keep Raw=true.
	shifted, localCost := local(a, b, n)
	clear(got)
	s, err := p.Evaluate(got, shifted, n, factorgrid.MergeTwoSideOptions{Raw: true, Full: true, MaxCells: 1 << 23})
	if err != nil {
		return nil, fmt.Errorf("local transform: %w", err)
	}
	if err := check("local transform", got); err != nil {
		return nil, err
	}
	row = append(row, localCost.hits, localCost.ring, localCost.verify, localCost.shift, s.Operations(),
		localCost.ring+localCost.verify+localCost.shift+s.Operations())

	fields := make([]string, len(row))
	for i, v := range row {
		fields[i] = fmt.Sprint(v)
	}
	return fields, nil
}

func run(w io.Writer, limit int, family string, seed uint64, exact bool) error {
	if limit != 16 && limit != 64 && limit != 256 {
		return fmt.Errorf("-max must be 16, 64 or 256")
	}
	if seed > math.MaxUint32 {
		return fmt.Errorf("-seed exceeds uint32")
	}
	families := []string{"patch", "kernel", "wide"}
	if family != "all" {
		if !slices.Contains(families, family) {
			return fmt.Errorf("-family must be all, patch, kernel or wide")
		}
		families = []string{family}
	}
	out := csv.NewWriter(w)
	header := []string{"family", "n", "seed", "wide_theory", "peak",
		"raw_full", "raw_selected", "raw_ops", "raw_cells", "full", "selected", "operations", "cells"}
	for _, code := range []struct{ name, metric string }{
		{"affine", "affine_errors"}, {"center", "center_errors"}, {"combined", "cross_pairs"},
		{"left", "left_runs"}, {"right", "right_runs"},
	} {
		header = append(header, code.metric)
		for _, suffix := range []string{"setup", "adds", "muls", "ops"} {
			header = append(header, code.name+"_"+suffix)
		}
	}
	header = append(header, "local_hits", "local_ring", "local_verify", "local_shift", "local_full", "local_ops")
	if err := out.Write(header); err != nil {
		return err
	}
	for _, name := range families {
		for root := 4; root*root <= limit; root *= 2 {
			fields, err := record(root, name, uint32(seed), exact)
			if err != nil {
				return fmt.Errorf("%s n=%d: %w", name, root*root, err)
			}
			if err := out.Write(fields); err != nil {
				return err
			}
		}
	}
	out.Flush()
	return out.Error()
}

func main() {
	limit := flag.Int("max", 64, "largest order (16, 64, 256)")
	family := flag.String("family", "all", "all, patch, kernel, or wide")
	seed := flag.Uint64("seed", uint64(defaultSeed), "unsigned 32-bit seed for wide only")
	exact := flag.Bool("big", false, "also recompute the reference with arbitrary precision")
	flag.Parse()
	if err := run(os.Stdout, *limit, *family, *seed, *exact); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
