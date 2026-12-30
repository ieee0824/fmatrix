// Command mergecheck checks costs and products, not elapsed time.
// Matrices below are in the orientation actually passed to Mul: rows
// are outputs, columns are input positions. Both tree axes compute A*x.
// The CSV reports per-RHS counts after checking all basis vectors and
// two dense products (one and four RHS columns) modulo 2^64.
//
//	go run ./tools/mergecheck
package main

import (
	"encoding/csv"
	"fmt"
	"math/bits"
	"os"
	"slices"
	"strconv"

	"fmatrix/factorgrid"
	"fmatrix/rowtrie"
)

type matrix struct {
	m, n int
	data []int64
}

func generate(m, n int, at func(int, int) int) matrix {
	b := matrix{m, n, make([]int64, m*n)}
	for i := range m {
		for j := range n {
			b.data[i*n+j] = int64(at(i, j))
		}
	}
	return b
}

func (b matrix) at(i, j int) int { return int(b.data[i*b.n+j]) }

func (b matrix) transpose() matrix {
	return generate(b.n, b.m, func(i, j int) int { return b.at(j, i) })
}

// Each of the first q outputs uses a different endpoint at both ends
// of a common run. Remaining outputs repeat the same two-point sum.
func duplicates(q, rows int) matrix {
	return generate(rows, 3*q, func(i, j int) int {
		if i >= q {
			if j == 0 || j == 3*q-1 {
				return 1
			}
		} else if j == i || (q <= j && j < 2*q) || j == 2*q+i {
			return 1
		}
		return 0
	})
}

func dense(r int, regular bool) matrix {
	q := 1 << r
	chunk := q
	if regular {
		chunk = 2 * q / r
	}
	n := q * chunk
	return generate(n, n, func(i, j int) int {
		code := i % q
		if j >= n/2 {
			code = (code + i/q) % q
		}
		v := 2 * ((code >> (j % chunk)) & 1)
		if regular {
			if i == j {
				v++
			}
			return 2 + v // Identity modulo two.
		}
		if i < bits.Len(uint(n-1)) {
			v += (j >> i) & 1
		}
		return 1 + v
	})
}

// The two off-diagonal blocks are transposes. A constant background
// preserves the positive alphabet and adds at most one local pattern.
func symmetric(b matrix, background int) matrix {
	return generate(b.m+b.n, b.m+b.n, func(i, j int) int {
		if i < b.n && j >= b.n {
			return b.at(j-b.n, i)
		}
		if j < b.n && i >= b.n {
			return b.at(i-b.n, j)
		}
		return background
	})
}

// Each input chunk contains a marker, a left selector, a common run
// and a right selector, all of length q. The first q*q outputs use
// markers throughout. Each remaining output is confined to one chunk.
func sparse(q int) matrix {
	return generate(2*q*q, 4*q*q, func(i, j int) int {
		chunk, t := j/(4*q), j%(4*q)
		if i < q*q {
			marker := i / q
			if chunk >= q/2 {
				marker = i % q
			}
			if t == marker {
				return 1
			}
		} else if i/q-q == chunk && (t == q+i%q || (2*q <= t && t < 3*q) || t == 3*q+i%q) {
			return 1
		}
		return 0
	})
}

// [C H; H 0] is nonsingular: every 4-by-4 diagonal block of H is J-I.
func sparseRegular(q int) matrix {
	c := symmetric(sparse(q), 0)
	n := c.n
	return generate(2*n, 2*n, func(i, j int) int {
		if i < n && j < n {
			return c.at(i, j)
		}
		if (i < n) != (j < n) && (i%n)/4 == (j%n)/4 && i%n != j%n {
			return 1
		}
		return 0
	})
}

type fixture struct {
	name string
	a    matrix
	// Reference totals from independent enumeration of restriction IDs.
	// Per RHS: flat, prefix, balanced, optimal intervals, reverse optimal.
	want [5]int
}

func fixtures() []fixture {
	id, rank := dense(3, false), dense(4, true)
	return []fixture{
		{"duplicates-16", duplicates(16, 256), [5]int{273, 273, 72, 48, 48}},
		{"distinct-16", duplicates(16, 17), [5]int{48, 273, 72, 48, 48}},
		{"dense-id", id, [5]int{924, 2453, 605, 558, 460}},
		{"dense-id-symmetric", symmetric(id, 1), [5]int{1788, 10490, 1375, 1122, 1122}},
		{"dense-regular", rank, [5]int{3403, 11548, 2128, 1902, 1908}},
		{"dense-regular-transposed", rank.transpose(), [5]int{3188, 9390, 1908, 1908, 1902}},
		{"dense-regular-symmetric", symmetric(rank, 2), [5]int{8763, 37387, 4294, 4068, 4068}},
		{"sparse-4", sparse(4), [5]int{86, 116, 68, 68, 68}},
		{"sparse-4-symmetric-regular", sparseRegular(4), [5]int{500, 580, 518, 456, 456}},
	}
}

type multiplier interface {
	Mul(dst, x []int64, width int, work []int64) error
}

type sample struct {
	width int
	x, y  []int64
}

func samples(a matrix) []sample {
	// All basis columns check the complete map, including orientation.
	id := make([]int64, a.n*a.n)
	for i := range a.n {
		id[i*a.n+i] = 1
	}
	tests := []sample{{a.n, id, slices.Clone(a.data)}}
	for _, w := range []int{1, 4} {
		x, y := make([]int64, a.n*w), make([]int64, a.m*w)
		for i := range x {
			x[i] = int64(uint64(i+1) * 0x9e3779b97f4a7c15)
		}
		x[0], x[1] = -1<<63, 1<<63-1
		for i, c := range a.data {
			for j := range w {
				y[i/a.n*w+j] += c * x[i%a.n*w+j]
			}
		}
		tests = append(tests, sample{w, x, y})
	}
	return tests
}

func verify(p multiplier, words int, tests []sample) error {
	work := make([]int64, words)
	for _, t := range tests {
		y := make([]int64, len(t.y))
		for i := range y {
			y[i] = -1
		}
		if err := p.Mul(y, t.x, t.width, work); err != nil {
			return fmt.Errorf("width %d: %w", t.width, err)
		}
		for i, v := range y {
			if v != t.y[i] {
				return fmt.Errorf("width %d, entry %d: got %d, want %d", t.width, i, v, t.y[i])
			}
		}
	}
	return nil
}

func compare(f fixture, records *[][]string) error {
	a := f.a
	if max(a.m, a.n) > 512 {
		return fmt.Errorf("oversized fixture")
	}
	z := 0
	for _, v := range a.data {
		if v != 0 {
			z++
		}
	}
	tests := samples(a)
	emit := func(method, axis string, adds, muls, words int, p multiplier) error {
		if err := verify(p, words, tests); err != nil {
			return fmt.Errorf("%s/%s: %w", method, axis, err)
		}
		s := strconv.Itoa
		*records = append(*records, []string{
			f.name, s(a.m), s(a.n), s(z), method, axis,
			s(adds), s(muls), s(adds + muls), s(words),
		})
		return nil
	}

	// Compile calls Optimize, then emits the same fixed-order layout.
	flat, layout, err := rowtrie.Compile(a.data, a.m, a.n, rowtrie.Options{})
	if err != nil {
		return err
	}
	if err := emit("rowtrie", "columns", int(layout.Additions), int(layout.Multiplies), flat.WorkLen(1), flat); err != nil {
		return err
	}
	dual := a.transpose()
	other, err := rowtrie.Optimize(dual.data, dual.m, dual.n, rowtrie.Options{})
	if err != nil {
		return err
	}
	got := [5]int{int(layout.Additions + layout.Multiplies)}
	for _, byRows := range []bool{false, true} {
		axis, bound, muls := "columns", int(layout.Additions), int(layout.Multiplies)
		if byRows {
			// All fixture rows and columns are active. Reversing the
			// transpose circuit changes its addition count by n-m.
			axis, bound, muls = "rows", int(other.Additions)+a.n-a.m, int(other.Multiplies)
		}
		for i, policy := range []struct {
			name string
			opt  factorgrid.MergeOptions
		}{
			{"prefix", factorgrid.MergeOptions{Mode: factorgrid.MergePrefix}},
			{"balanced", factorgrid.MergeOptions{Mode: factorgrid.MergeBalanced}},
			{"intervals", factorgrid.MergeOptions{Mode: factorgrid.MergeIntervals}},
		} {
			opt := policy.opt
			opt.ByRows = byRows
			opt.Gates = 2 * a.m * a.n
			p, err := factorgrid.CompileMerge(a.data, a.m, a.n, opt)
			if err != nil {
				return fmt.Errorf("%s/%s: %w", policy.name, axis, err)
			}
			st := p.Stats()
			if st.Multiplies != muls || (opt.Mode == factorgrid.MergeIntervals && st.Additions > bound) {
				return fmt.Errorf("%s/%s: %d products (want %d), %d additions (interval bound %d)",
					policy.name, axis, st.Multiplies, muls, st.Additions, bound)
			}
			bound = min(bound, st.Additions)
			if err := emit(policy.name, axis, st.Additions, st.Multiplies, p.WorkLen(), p); err != nil {
				return err
			}
			if !byRows {
				got[i+1] = st.Additions + st.Multiplies
			} else if opt.Mode == factorgrid.MergeIntervals {
				got[4] = st.Additions + st.Multiplies
			}
		}
	}
	if got != f.want {
		return fmt.Errorf("operation totals %v, want %v", got, f.want)
	}
	return nil
}

func main() {
	records := [][]string{{
		"fixture", "rows", "cols", "nnz", "method", "tree_axis",
		"additions", "multiplies", "ops_per_rhs", "work_int64",
	}}
	for _, f := range fixtures() {
		if err := compare(f, &records); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", f.name, err)
			os.Exit(1)
		}
	}
	if err := csv.NewWriter(os.Stdout).WriteAll(records); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
