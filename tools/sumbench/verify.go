package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"slices"

	"fmatrix/internal/single"
)

type batch struct {
	n            int
	b, out, want []int64
}

func queries(d sample, n int) batch {
	q := batch{n: n, b: rhs(d.k, n), out: make([]int64, d.m*n), want: make([]int64, d.m*n*changes)}
	// Independent i,j,h implementation. Integer bound also certifies
	// ordinary FP32 products and their partial sums on the tested data.
	check(d.k*128*128 <= 1<<24, "FP32 exactness bound")
	for z := range changes {
		for i := range d.m {
			for j := range n {
				var v int64
				for h := range d.k {
					v += int64(d.a[i*d.k+h]) * q.b[(z*d.k+h)*n+j]
				}
				q.want[(z*d.m+i)*n+j] = v
			}
		}
	}
	return q
}

func (q batch) method(name string, p plan) single.Method {
	words := p.words
	if !p.fixed {
		words *= q.n
	}
	work := make([]int64, words)
	stride := len(q.b) / changes
	for i := range q.out {
		q.out[i] = 99999999
	}
	for z := range changes {
		die(p.mul(q.out, q.b[z*stride:(z+1)*stride], q.n, work))
		check(slices.Equal(q.out, q.want[z*len(q.out):(z+1)*len(q.out)]), name+" wrong result")
	}
	return single.Method{Name: name, Run: func() {
		for z := range changes {
			die(p.mul(q.out, q.b[z*stride:(z+1)*stride], q.n, work))
		}
	}}
}

func (q batch) blas(d sample) single.Method {
	a, b, z := make([]float32, len(d.a)), make([]float32, len(q.b)), make([]float32, len(q.out))
	for i, x := range d.a {
		a[i] = float32(x)
	}
	for i, x := range q.b {
		b[i] = float32(x)
	}
	for x := range changes {
		rhs := b[x*d.k*q.n : (x+1)*d.k*q.n]
		if q.n == 1 {
			single.SGEMV(z, a, rhs, d.m, d.k, d.k)
		} else {
			single.SGEMM(z, a, rhs, d.m, d.k, q.n, d.k)
		}
		for i, y := range z {
			check(y == float32(q.want[x*len(z)+i]), "FP32 reference")
		}
	}
	batch := single.BLASSequence(z, a, b, d.m, d.k, q.n, d.k, q.n == 1, changes)
	return single.Method{Name: "blas", Run: func() { batch(1) }, Batch: batch}
}

func record(w *csv.Writer, v ...any) {
	x := make([]string, len(v))
	for i, a := range v {
		x[i] = fmt.Sprint(a)
	}
	die(w.Write(x))
}

func counts(data []sample) {
	w := csv.NewWriter(os.Stdout)
	record(w, "case", "group", "m", "k", "nnz", "method", "adds", "muls", "payload_B", "retained_B", "work_B_per_rhs", "blocks", "atoms", "lower", "certified", "twins", "duplicates", "private", "wedges", "parts", "joins", "small", "omissions", "residual_edges")
	for _, d := range data {
		nnz := 0
		for _, x := range d.a {
			if x != 0 {
				nnz++
			}
		}
		batch := []batch{queries(d, 1), queries(d, 4), queries(d, 16)}
		for _, name := range recipes(d) {
			p := compile(d, name)
			for _, q := range batch {
				q.method(name, p)
			}
			s := p.summary
			check(p.payload <= p.retained, "retained bytes")
			record(w, d.name, d.group, d.m, d.k, nnz, name, p.adds, p.muls, p.payload, p.retained, 8*p.words, p.blocks, s.Atoms, s.LowerBound, s.Rows > 0 && s.Optimal(),
				s.DuplicateAtoms, s.DuplicateRows, s.Private, s.Wedges, s.Parts, s.JoinAdds, s.ExactCores, s.Omissions, s.CoreEdges)
		}
		if single.BLASSequence != nil {
			for _, q := range batch {
				q.blas(d)
			}
		}
		w.Flush()
		die(w.Error())
		fmt.Fprintln(os.Stderr, "verified", d.name)
	}
}
