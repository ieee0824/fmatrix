// Command twoside compares arithmetic counts on two exact integer
// families. Every candidate and the fixed left program are checked
// against a direct dense product. No elapsed times are collected.
//
//	go run ./tools/mergecheck/twoside -max 64
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"math/bits"
	"os"
	"slices"

	"fmatrix/factorgrid"
)

func bit(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// The first family rewards small exception lists. The second separates
// grouping right inputs from grouping their computed contributions.
func matrices(root int, kernel bool) ([]int64, []int64) {
	n := root * root
	a, b := make([]int64, n*n), make([]int64, n*n)
	for k := range n {
		freq := 1
		if k != 0 {
			freq = n / (k & -k)
		}
		for j := range n {
			a[k*n+j] = 1 + bit(k == j)
			b[k*n+j] = a[k*n+j]
			if kernel {
				sign := 1 - 2*(bits.OnesCount(uint(k&j))&1)
				b[k*n+j] += int64(64*n) * int64(2*n+sign*freq)
			}
		}
	}
	for u := range n / 8 {
		x, y, z, h := 8*u+1, 8*u+2, 8*u+3, 8*u+4
		for i := range n {
			var v int64
			if kernel {
				a[i*n+h] = int64(2*(i%root)+1) + bit(i == h) + int64(4*root)*bit(i == z)
				v = int64(4*(i+1)+1) + bit(i == z)
			} else {
				f := i / root
				if u/root%2 != 0 {
					f = i % root
				}
				mask := int64(bits.OnesCount(uint((u%root)&f)) & 1)
				a[i*n+x] += 2 * mask
				a[i*n+y] += 2 * mask
				a[i*n+h] = int64(2*(i+1)*(u+1)+1) + bit(i == h)
				v = int64(2*(4+(u+1)*i)+1) + bit(i == z)
				b[x*n+i] += int64(4*n*n + 8)
				b[y*n+i] += int64(4*n*n + 8)
			}
			a[i*n+z] = a[i*n+x] + a[i*n+y]
			b[x*n+i] -= v
			b[y*n+i] -= v
			b[z*n+i] = v
		}
	}
	return a, b
}

func dense(a, b []int64, n int) []int64 {
	y := make([]int64, n*n)
	for i := range n {
		for k := range n {
			for j := range n {
				y[i*n+j] += a[i*n+k] * b[k*n+j]
			}
		}
	}
	return y
}

func oneSide(t *factorgrid.MergeTree, n int) uint64 {
	s := t.Stats()
	return uint64(s.Additions+s.Multiplies) * uint64(n)
}

func compare(out *csv.Writer, root int, family string) error {
	n := root * root
	a, b := matrices(root, family == "kernel")
	want := dense(a, b, n)
	tree, err := factorgrid.CompileMerge(a, n, n, factorgrid.MergeOptions{})
	if err != nil {
		return err
	}
	got := make([]int64, n*n)
	if err := tree.Mul(got, b, n, make([]int64, tree.WorkLen())); err != nil {
		return err
	}
	if !slices.Equal(got, want) {
		return fmt.Errorf("left product mismatch at %s n=%d", family, n)
	}
	bt := make([]int64, n*n)
	for i := range n {
		for j := range n {
			bt[i*n+j] = b[j*n+i]
		}
	}
	right, err := factorgrid.CompileMerge(bt, n, n, factorgrid.MergeOptions{})
	if err != nil {
		return err
	}
	p, err := tree.TwoSide()
	if err != nil {
		return err
	}
	for _, raw := range []bool{true, false} {
		for _, full := range []bool{true, false} {
			opt := factorgrid.MergeTwoSideOptions{Raw: raw, Full: full, MaxCells: 1 << 23}
			clear(got)
			s, err := p.Evaluate(got, b, n, opt)
			if err != nil {
				return err
			}
			if !slices.Equal(got, want) {
				return fmt.Errorf("product mismatch at %s n=%d %+v", family, n, opt)
			}
			record := []any{family, n, oneSide(tree, n), oneSide(right, n), raw, full,
				s.SelectedOperations(), s.Operations(), s.Products, s.TableAdds, s.DiscardedAdds,
				s.BaseAdds, s.Differences, s.Corrections, s.Cuts, s.Tables, s.Cells, s.Blocked, s.Resumed}
			fields := make([]string, len(record))
			for i, v := range record {
				fields[i] = fmt.Sprint(v)
			}
			if err := out.Write(fields); err != nil {
				return err
			}
		}
	}
	return nil
}

func run(w io.Writer, limit int) error {
	if limit != 16 && limit != 64 && limit != 256 {
		return fmt.Errorf("-max must be 16, 64 or 256")
	}
	out := csv.NewWriter(w)
	if err := out.Write([]string{"family", "n", "left", "right", "raw", "full", "selected",
		"operations", "products", "table_adds", "discarded_adds", "base_adds", "differences",
		"corrections", "cuts", "tables", "cells", "blocked", "resumed"}); err != nil {
		return err
	}
	for _, family := range []string{"patch", "kernel"} {
		for root := 4; root*root <= limit; root *= 2 {
			if err := compare(out, root, family); err != nil {
				return err
			}
		}
	}
	out.Flush()
	return out.Error()
}

func main() {
	limit := flag.Int("max", 64, "largest square order (16, 64, 256)")
	flag.Parse()
	if err := run(os.Stdout, *limit); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
