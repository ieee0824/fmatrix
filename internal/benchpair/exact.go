package benchpair

import (
	"fmt"
	"math"

	"fmatrix/internal/single"
)

// Protect the conversion and ordinary dot-product reductions in
// any order. The absolute-value bound is sufficient, not necessary.
func magnitude(v []int64) uint64 {
	var bound uint64
	for _, x := range v {
		u := uint64(x)
		if x < 0 {
			u = 0 - u
		}
		bound = max(bound, u)
	}
	return bound
}

func exact(left, right uint64, k int, bits uint) bool {
	if k < 1 || bits > 53 {
		return false
	}
	limit := uint64(1) << bits
	return left <= limit && right <= limit && (left == 0 || right <= limit/left/uint64(k))
}

type seq[T float32 | float64] func(y, a, b []T, m, k, n, count int) func(int)

func asFloat[T float32 | float64](a []int64) []T {
	b := make([]T, len(a))
	for i, v := range a {
		b[i] = T(v)
	}
	return b
}

func floatMethod[T float32 | float64](name string, a []int64, x, want [Changes][]int64, m, k, n int, f seq[T]) single.Method {
	left := asFloat[T](a)
	right := make([]T, 0, Changes*len(x[0]))
	y := make([]T, len(want[0]))
	check := func(j int, run func(int)) {
		for i, v := range want[j] {
			y[i] = T(^v)
		}
		run(1)
		for i, v := range want[j] {
			if y[i] != T(v) {
				panic(fmt.Sprintf("%s product %d index %d", name, j, i))
			}
		}
	}
	for j, b := range x {
		start := len(right)
		for _, v := range b {
			right = append(right, T(v))
		}
		check(j, f(y, left, right[start:], m, k, n, 1))
	}
	batch := f(y, left, right, m, k, n, Changes)
	check(Changes-1, batch)
	return single.Method{Name: name, Run: func() { batch(1) }, Batch: batch}
}

// AddExact appends double BLAS (blas), and optionally single (blas32),
// in Accelerate builds. Preconverted right matrices and outputs have
// native floating point types. No conversion is in the product timer.
// Call only on the goroutine locked by single.Start.
func AddExact(ms []single.Method, a []int64, x, want [Changes][]int64, m, k, n int, fp32 bool) []single.Method {
	if single.DoubleSequence == nil {
		return ms
	}
	if m <= 0 || k <= 0 || n <= 0 || len(a)%k != 0 || len(a)/k != m {
		panic("bad BLAS dimensions")
	}
	var right uint64
	for i, b := range x {
		if len(b) > math.MaxInt/Changes || len(b)%n != 0 || len(b)/n != k || len(want[i])%n != 0 || len(want[i])/n != m {
			panic("bad BLAS buffers")
		}
		right = max(right, magnitude(b))
	}
	bits := uint(53)
	if fp32 {
		bits = 24
	}
	if !exact(magnitude(a), right, k, bits) {
		panic("integer product outside exact BLAS range")
	}
	ms = append(ms, floatMethod[float64]("blas", a, x, want, m, k, n, single.DoubleSequence))
	if fp32 {
		ms = append(ms, floatMethod[float32]("blas32", a, x, want, m, k, n, func(y, l, b []float32, m, k, n, count int) func(int) {
			return single.BLASSequence(y, l, b, m, k, n, k, n == 1, count)
		}))
	}
	return ms
}

// BLAS setup starts with the row-major int64 left matrix. No
// packing is retained across calls.
var keep64 []float64
var keep32 []float32

func AddConversions(ms []single.Method, a []int64, cap int, fp32 bool) []single.Method {
	if single.DoubleSequence != nil {
		ms = append(ms, single.Method{Name: "blas", Cap: cap, Run: func() { keep64 = asFloat[float64](a) }})
		if fp32 {
			ms = append(ms, single.Method{Name: "blas32", Cap: cap, Run: func() { keep32 = asFloat[float32](a) }})
		}
	}
	return ms
}
