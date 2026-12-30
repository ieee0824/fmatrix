// Command offsets fits row and column constants to a complete integer
// table. It verifies each compressed result and reports work counts.
//
//	go run ./tools/mergecheck/offsets -n 32
//	go run ./tools/mergecheck/offsets -audit
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
)

type fixture struct {
	name        string
	left, right []uint64
	dense       []int64
	sparse      []entry
}

func ones(n int) []uint64 {
	v := make([]uint64, n)
	for i := range v {
		v[i] = 1
	}
	return v
}

func sample(name string, n int) fixture {
	switch name {
	case "tight", "column-win", "balanced-tight":
		t := uint64(n)
		k := t * t
		f := fixture{
			name: name,
			left: []uint64{k + 2, k, t, 1, 1}, right: []uint64{1, k - 2*t, 3*k + 2*t, 4 * k},
			dense: []int64{
				1, -1, 0, 0,
				0, -1, 0, 0,
				0, 0, 0, 1,
				0, 0, 0, 0,
				0, 0, 2, 0,
			},
		}
		if name == "column-win" {
			f.left, f.right = []uint64{1, 3, 3}, []uint64{2, 2, 1}
			f.dense = []int64{1, 1, 1, 1, 1, 0, 1, 0, 0}
		}
		if name == "balanced-tight" {
			f.left = []uint64{3*t + 1, 4*t - 1, t}
			f.right = slices.Clone(f.left)
			f.dense = []int64{0, 0, 0, 0, 0, -1, 0, 1, 0}
		}
		for pos, z := range f.dense {
			if z != 0 {
				f.sparse = append(f.sparse, entry{pos / len(f.right), pos % len(f.right), z})
			}
		}
		return f
	case "boundary":
		n = 4
	case "past-boundary":
		n = 8
	case "cross":
		n = 10
	case "weighted":
		n = 3
	}
	f := fixture{name: name, left: ones(n), right: ones(n), dense: make([]int64, n*n)}
	if name == "weighted" {
		f.right[0] = 2
	}
	if name == "fanout" {
		for i := range n {
			f.left[i], f.right[i] = 16, 16
		}
	}
	for i := range n {
		for j := range n {
			var z int64
			switch name {
			case "affine", "fanout":
				z = int64(2 + i + j)
				if i == j {
					z++
				}
			case "spikes":
				if i == 0 {
					z += 7
				}
				if j == 0 {
					z -= 11
				}
				if i == j {
					z++
				}
			case "single":
				if i == n-1 && j == n-1 {
					z = 1
				}
			case "product":
				z = int64((i + 1) * (j + 1))
			case "cross":
				if i == 0 && 1 <= j && j <= 4 || j == 0 && 1 <= i && i <= 4 {
					z = 1
				}
			case "boundary", "past-boundary":
				t, width := n/2, n/4
				if name == "past-boundary" {
					width++
				}
				if i/t != j/t && (j+n-i)%t < width {
					z = int64(1 - 2*(i/t))
				}
			case "weighted":
				if i+j <= 1 {
					z = 1
				}
			default:
				panic("unknown offsets family")
			}
			f.dense[i*n+j] = z
			if z != 0 {
				f.sparse = append(f.sparse, entry{i, j, z})
			}
		}
	}
	return f
}

// Verification expands the entire result. It is separate from the
// measured classification and streaming of the residuals.
func (f fixture) verify(p *problem, t result) (int, cost, error) {
	n := len(f.right)
	out := make([]int64, len(f.dense))
	for i, u := range t.u {
		for j, v := range t.v {
			out[i*n+j] = u + v
		}
	}
	var weight uint64
	count := 0
	work := p.emit(t, func(e entry) {
		out[e.i*n+e.j] += e.z
		weight += f.left[e.i] * f.right[e.j]
		count++
	})
	if !slices.Equal(out, f.dense) || weight != t.weight {
		return count, work, fmt.Errorf("reconstruction or weight mismatch: %s %s", f.name, t.method)
	}
	return count, work, nil
}

var header = []string{
	"family", "source", "rows", "cols", "nnz", "mass", "method", "chosen",
	"residuals", "weight", "row_max", "column_max", "edge_max", "certificate",
	"input_reads", "index_writes", "validation_terms",
	"terms", "keys", "moves", "radix_passes", "small_comparisons", "hist_updates", "probes", "ring_ops",
	"emit_terms", "emit_keys", "emit_moves", "emit_radix_passes", "emit_small_comparisons",
	"emit_hist_updates", "emit_probes", "emit_ring_ops", "emit_index_writes",
}

func write(out *csv.Writer, values ...any) error {
	fields := make([]string, len(values))
	for i, v := range values {
		fields[i] = fmt.Sprint(v)
	}
	return out.Write(fields)
}

func compare(out *csv.Writer, f fixture, sparse bool) error {
	var p *problem
	var err error
	source := "dense"
	if sparse {
		source = "sparse"
		p, err = sparseProblem(f.left, f.right, f.sparse)
	} else {
		p, err = denseProblem(f.left, f.right, f.dense)
	}
	if err != nil {
		return err
	}
	for _, method := range []string{"keep", "rows", "columns", "row-anchor", "column-anchor", "row-then-column", "column-then-row", "choose", "early", "balanced"} {
		var t result
		if method == "balanced" {
			t = p.balanced(p.choose(true))
		} else if method == "choose" || method == "early" {
			t = p.choose(method == "early")
		} else {
			t = p.candidate(method)
		}
		n, e, err := f.verify(p, t)
		if err != nil {
			return err
		}
		w := t.work
		err = write(out, f.name, source, len(p.rows), len(p.cols), p.nnz, p.total, method, t.method,
			n, t.weight, t.rowMax, t.colMax, t.edgeMax, t.certificate(p.total),
			p.prep.reads, p.prep.placements, p.prep.terms,
			w.terms, w.keys, w.moves, w.passes, w.comparisons, w.updates, w.probes, w.ring,
			e.terms, e.keys, e.moves, e.passes, e.comparisons, e.updates, e.probes, e.ring, e.placements)
		if err != nil {
			return err
		}
	}
	return nil
}

func run(w io.Writer, n int, audit bool) error {
	out := csv.NewWriter(w)
	if audit {
		if err := writeAudit(out); err != nil {
			return err
		}
	} else {
		if n < 8 || n > 256 {
			return fmt.Errorf("-n must be in 8..256")
		}
		if err := out.Write(header); err != nil {
			return err
		}
		for _, name := range []string{"affine", "fanout", "spikes", "single", "product", "cross", "boundary", "past-boundary", "weighted", "column-win", "tight", "balanced-tight"} {
			f := sample(name, n)
			for _, sparse := range []bool{false, true} {
				if err := compare(out, f, sparse); err != nil {
					return err
				}
			}
		}
	}
	out.Flush()
	return out.Error()
}

func main() {
	n := flag.Int("n", 32, "size for scalable families (8..256)")
	audit := flag.Bool("audit", false, "exhaust all 3x3 binary tables and 64 weight patterns")
	stdin := flag.Bool("stdin", false, "read one JSON table and stream offsets and residuals")
	flag.Parse()
	var err error
	switch {
	case *stdin && *audit:
		err = fmt.Errorf("-stdin and -audit cannot be combined")
	case *stdin:
		err = stream(os.Stdin, os.Stdout)
	default:
		err = run(os.Stdout, *n, *audit)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
