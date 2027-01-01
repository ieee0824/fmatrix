package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"

	"gonum.org/v1/gonum/blas"
	"gonum.org/v1/gonum/blas/gonum"
)

// A zero on the left skips a whole scaled row addition in Gonum's
// serial, untransposed SGEMM. Packing on the right preserves these skips.
// Stay below its four-block worker threshold for all three products.
func axisCases() []rectCase {
	var out []rectCase
	for j, tag := range []string{"", "-a", "-b"} {
		for _, s := range [][3]int{{64, 512, 192}, {192, 512, 64}, {63, 127, 191}, {63, 2047, 127}} {
			m, k, n := s[0], s[1], s[2]
			if ((m+63)/64)*((n+63)/64) >= 4 {
				panic("Gonum worker threshold")
			}
			out = append(out, rectCase{fmt.Sprintf("axis-%d%s", n, tag), m, k, n, []uint64{553, 17553, 18553}[j]})
		}
	}
	return out
}

func axisJobs() []benchpair.Job {
	return gonumJobs("axis", axisCases())
}

// Hold M, K and the left input fixed as only N varies across
// independent jobs within a seed. None reaches four output blocks.
func widthCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, n := range []int{32, 64, 72, 80, 96, 128, 192} {
			out = append(out, rectCase{fmt.Sprintf("width-%d%s", n, tag), 64, 512, n, []uint64{25553, 26553, 27553}[i]})
		}
	}
	return out
}

func gonumJobs(group string, cases []rectCase) []benchpair.Job {
	var jobs []benchpair.Job
	for _, c := range cases {
		if ((c.m+63)/64)*((c.n+63)/64) >= 4 {
			panic("Gonum worker threshold")
		}
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: group, M: c.m, K: c.k, N: c.n,
			Methods: func() []single.Method { return makeAxis(drawRows(c)) }})
	}
	return jobs
}

func axisFloat(src []int8) []float32 {
	out := make([]float32, len(src))
	for i, x := range src {
		out[i] = float32(x)
	}
	return out
}

// Join the two halves of each equal-width interval. An odd
// trailing low element is passed to GEMM unchanged and left in place.
func axisFold(src []float32, rows, width int) []float32 {
	w := (width + 1) / 2
	out := make([]float32, rows*w)
	for r := range rows {
		x := src[r*width:][:width]
		y := out[r*w:][:w]
		copy(y, x[:w])
		for j, h := range x[w:] {
			y[j] += 4096 * h
		}
	}
	return out
}

func axisSplit(x []float32, middle int) {
	for j := range x[middle:] {
		z := int32(x[j])
		q := (z + 2048) >> 12
		x[j], x[middle+j] = float32(z-4096*q), float32(q)
	}
}

func makeAxis(r *rowData) []single.Method {
	m, k, n := r.m, r.k, r.n
	halfM, halfN := (m+1)/2, (n+1)/2
	dst := make([]float32, m*n)
	left := axisFloat(r.a)
	rows := make([]float32, halfM*k)
	copy(rows, left[:halfM*k])
	for i, v := range left[halfM*k:] {
		rows[i] += 4096 * v
	}
	var plain, cols [benchpair.Changes][]float32
	for h, b := range r.b {
		plain[h] = axisFloat(b)
		cols[h] = axisFold(plain[h], k, n)
	}
	g := gonum.Implementation{}
	return []single.Method{
		r.verify("dense", dst, func(j int) {
			g.Sgemm(blas.NoTrans, blas.NoTrans, m, n, k, 1, left, k, plain[j], n, 0, dst, n)
		}),
		r.verify("rows", dst, func(j int) {
			g.Sgemm(blas.NoTrans, blas.NoTrans, halfM, n, k, 1, rows, k, plain[j], n, 0, dst, n)
			axisSplit(dst, halfM*n)
		}),
		r.verify("cols", dst, func(j int) {
			g.Sgemm(blas.NoTrans, blas.NoTrans, m, halfN, k, 1, left, k, cols[j], halfN, 0, dst, n)
			for i := range m {
				axisSplit(dst[i*n:][:n], halfN)
			}
		}),
	}
}
