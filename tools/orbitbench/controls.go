package main

import (
	"errors"
	"math"
	"unsafe"

	"fmatrix/factorgrid"
	"fmatrix/internal/flowcases"
	"fmatrix/rowsum"
)

// One kernel for the benchmark widths, with either signed byte or
// word-sized input. Accumulation and output always use int64.
type coefficient interface{ int8 | int64 }

type dense[T coefficient] struct {
	a    []T
	m, k int
}

func (p *dense[T]) WorkLen(int) int { return 0 }
func (p *dense[T]) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + uint64(cap(p.a))*uint64(unsafe.Sizeof(T(0)))
}
func (p *dense[T]) Operations() (int, int) { return len(p.a), len(p.a) }

var badDimensions = errors.New("bad benchmark dimensions")

func (p *dense[T]) Mul(y, x []int64, n int, _ []int64) error {
	if (n != 1 && n != 4) || len(y) != p.m*n || len(x) != p.k*n {
		return badDimensions
	}
	if n == 1 {
		for i := range p.m {
			var sum int64
			for j, t := range p.a[i*p.k:][:p.k] {
				sum += int64(t) * x[j]
			}
			y[i] = sum
		}
	} else {
		for i := range p.m {
			var a, b, c, d int64
			for j, t := range p.a[i*p.k:][:p.k] {
				z := x[4*j:][:4]
				v := int64(t)
				a += v * z[0]
				b += v * z[1]
				c += v * z[2]
				d += v * z[3]
			}
			z := y[4*i:][:4]
			z[0], z[1], z[2], z[3] = a, b, c, d
		}
	}
	return nil
}

// Leave out the entire coefficient array on {0,1} data. Use short
// column indices for all 81 matrices, including the dense controls.
type csr[T coefficient] struct {
	k      int
	end    []int32
	ids    []uint16
	values []T
}

func sparse[T coefficient](a []int64, m, k int) *csr[T] {
	if m < 1 || k < 1 || k > 1<<16 || len(a) > math.MaxInt32 || len(a) != m*k {
		panic("csr dimensions")
	}
	nnz := 0
	binary := true
	for _, v := range a {
		if v == 0 {
			continue
		}
		nnz++
		binary = binary && v == 1
	}
	z := &csr[T]{k: k, end: make([]int32, m), ids: make([]uint16, 0, nnz)}
	if !binary {
		z.values = make([]T, 0, nnz)
	}
	for i := range m {
		for j, v := range a[i*k:][:k] {
			if v == 0 {
				continue
			}
			z.ids = append(z.ids, uint16(j))
			if !binary {
				if int64(T(v)) != v {
					panic("coefficient overflow")
				}
				z.values = append(z.values, T(v))
			}
		}
		z.end[i] = int32(len(z.ids))
	}
	return z
}

func (p *csr[T]) WorkLen(int) int { return 0 }
func (p *csr[T]) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 4*uint64(cap(p.end)) + 2*uint64(cap(p.ids)) +
		uint64(unsafe.Sizeof(T(0)))*uint64(cap(p.values))
}
func (p *csr[T]) Operations() (int, int) { return len(p.values), len(p.ids) }
func (p *csr[T]) Mul(y, x []int64, n int, _ []int64) error {
	if (n != 1 && n != 4) || len(y) != len(p.end)*n || len(x) != p.k*n {
		return badDimensions
	}
	var start int32
	if n == 1 {
		for i, end := range p.end {
			var sum int64
			if p.values == nil {
				for _, j := range p.ids[start:end] {
					sum += x[j]
				}
			} else {
				for t := start; t < end; t++ {
					sum += int64(p.values[t]) * x[p.ids[t]]
				}
			}
			y[i] = sum
			start = end
		}
	} else {
		for i, end := range p.end {
			var a, b, c, d int64
			if p.values == nil {
				for _, j := range p.ids[start:end] {
					z := x[int(j)*4:][:4]
					a += z[0]
					b += z[1]
					c += z[2]
					d += z[3]
				}
			} else {
				for t := start; t < end; t++ {
					z := x[int(p.ids[t])*4:][:4]
					v := int64(p.values[t])
					a += v * z[0]
					b += v * z[1]
					c += v * z[2]
					d += v * z[3]
				}
			}
			z := y[4*i:][:4]
			z[0], z[1], z[2], z[3] = a, b, c, d
			start = end
		}
	}
	return nil
}

type binaryTape struct{ *factorgrid.MergeTape }

func (p binaryTape) WorkLen(n int) int      { return p.WorkLenFor(n) }
func (p binaryTape) Operations() (int, int) { s := p.Stats(); return s.Multiplies, s.Additions }

func control(a instance, method string) product {
	m, k := a.M, a.K
	switch method {
	case "dense":
		return &dense[int64]{a.A, m, k}
	case "dense8":
		b := make([]int8, len(a.A))
		for j, v := range a.A {
			if int64(int8(v)) != v {
				panic("byte range")
			}
			b[j] = int8(v)
		}
		return &dense[int8]{b, m, k}
	case "csr":
		if a.small() {
			return sparse[int8](a.A, m, k)
		}
		return sparse[int64](a.A, m, k)
	case "csc", "ddc4zero":
		p, e := flowcases.Compile(method, a.A, m, k)
		must(e)
		return p
	case "binary":
		tree, e := factorgrid.CompileMerge(a.A, m, k, factorgrid.MergeOptions{Gates: 2 * len(a.A), Mode: factorgrid.MergeIntervals})
		must(e)
		p, e := tree.Tape(factorgrid.MergeBinaryTape)
		must(e)
		return binaryTape{p}
	case "stream":
		p, _, e := rowsum.CompileStream(a.A, m, k, rowsum.Options{})
		must(e)
		return p
	case "path":
		return compilePath(a.A, m, k)
	default:
		panic(method)
	}
}
