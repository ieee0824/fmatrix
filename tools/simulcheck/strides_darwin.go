//go:build goexperiment.simd && darwin && cgo && accelerate

package main

/*
#cgo LDFLAGS: -framework Accelerate
#define ACCELERATE_NEW_LAPACK
#include <Accelerate/Accelerate.h>

// Only the ordinary (unpacked) comparison. As for single.BLASSequence,
// repeat inside C and cycle through the same four right inputs. Store
// both halves directly into the final row-major matrix using ldc=n.
static void split_reference(int reps, int count, int m, int k, int n,
    float *a, float *b, float *c) {
    int h=(n+1)/2;
    for (int r=0; r<reps; ++r) {
        for (int j=0; j<count; ++j) {
            float *x=b+(size_t)j*k*n;
            cblas_sgemm(CblasRowMajor,CblasNoTrans,CblasNoTrans,m,h,k,
                1,a,k,x,h,0,c,n);
            if (h<n) {
                cblas_sgemm(CblasRowMajor,CblasNoTrans,CblasNoTrans,m,n-h,k,
                    1,a,k,x+(size_t)k*h,n-h,0,c+h,n);
            }
        }
    }
}
*/
import "C"

import (
	"math"
	"unsafe"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func init() { stridesMethods = makeStrides }

func (r *rowData) splitReference(w *rowWork) single.Method {
	m, k, n := r.m, r.k, r.n
	h, size := (n+1)/2, k*n
	const count = benchpair.Changes
	b := make([]float32, (2*count-1)*size)
	for j := range 2*count - 1 {
		in, out := w.b[j%count], b[j*size:][:size]
		for y := range k {
			row := in[y*n:][:n]
			copy(out[y*h:][:h], row[:h])
			copy(out[k*h+y*(n-h):][:n-h], row[h:])
		}
	}
	if len(w.expanded) != m*k || len(w.dst) < m*n || min(m, k, n) < 1 || max(m, k, n) > math.MaxInt32 {
		panic("split GEMM shape")
	}
	seq := func(j int) func(int) {
		x := b[j*size:][:count*size]
		return func(reps int) {
			if reps < 1 || reps > math.MaxInt32 {
				panic("split repetitions")
			}
			C.split_reference(C.int(reps), C.int(count), C.int(m), C.int(k), C.int(n),
				(*C.float)(unsafe.Pointer(&w.expanded[0])),
				(*C.float)(unsafe.Pointer(&x[0])), (*C.float)(unsafe.Pointer(&w.dst[0])))
		}
	}
	for j := range count {
		run := seq(j)
		for _, reps := range []int{1, 2} {
			for i := range w.dst {
				w.dst[i] = 9999
			}
			run(reps)
			for i, v := range r.want[(j+count-1)%count] {
				if w.dst[i] != float32(v) {
					panic("split reference result")
				}
			}
		}
	}
	f := seq(0)
	return single.Method{Name: "split", Run: func() { f(1) }, Batch: f}
}

func (r *rowData) columnProduct(dst, a, b []float32) {
	single.SGEMM(dst, a, b, r.m, r.k, (r.n+1)/2, r.k)
	unfoldColumns(dst, r.m, r.n)
}

func makeStrides(r *rowData) []single.Method {
	w := r.work(2 * ((r.m + 1) / 2))
	ordinary := r.referenceLoop(w)
	split := r.splitReference(w)
	var cols [benchpair.Changes][]float32
	var plainB, pairedB [benchpair.Changes][]byte
	for j, b := range r.b {
		cols[j] = axisFold(w.b[j], r.k, r.n)
		plainB[j] = storePlain(b)
		pairedB[j] = storeColumns(b, r.k, r.n)
	}
	enc := storeRows(r.a, r.m, r.k)
	left, right := w.left[:(r.m+1)/2*r.k], w.right[:r.k*((r.n+1)/2)]
	return []single.Method{
		ordinary, split,
		r.verify("rows", w.dst, func(j int) { r.product2(w.dst, w.pair, w.b[j]) }),
		r.verify("cols", w.dst, func(j int) { r.columnProduct(w.dst, w.expanded, cols[j]) }),
		r.verify("plain5", w.dst, func(j int) {
			readPlain(w.left, enc.dense)
			readPlain(w.right, plainB[j])
			single.SGEMM(w.dst, w.left, w.right, r.m, r.k, r.n, r.k)
		}),
		r.verify("rows5", w.dst, func(j int) {
			readFive(left, enc.five)
			readPlain(w.right, plainB[j])
			r.product2(w.dst, left, w.right)
		}),
		r.verify("cols5", w.dst, func(j int) {
			readPlain(w.left, enc.dense)
			readFive(right, pairedB[j])
			r.columnProduct(w.dst, w.left, right)
		}),
	}
}
