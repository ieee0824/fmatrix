//go:build darwin && cgo && accelerate

package main

/*
#cgo LDFLAGS: -framework Accelerate
#define ACCELERATE_NEW_LAPACK
#include <Accelerate/Accelerate.h>
*/
import "C"

import (
	"math"
	"runtime"
	"unsafe"
)

func init() { exactDoubleProduct = verifyByteBands }

// Up to 8192 terms, each bounded by 255^2, are exact in FP64 in any
// summation order. Compare directly as doubles, without rounding the
// independent result to FP32. All products outside this subset and all
// discrepancies are checked by the ordinary scalar FP64 error code.
func verifyByteProduct(reply []byte, x problem) bool {
	if len(x.a) != x.m*x.k {
		return false
	}
	return verifyByteBands(reply, x, newCheckBand(x, nil))
}

func verifyByteBands(reply []byte, x problem, source *checkBand) bool {
	m, k, n := x.m, x.k, x.n
	if min(m, k, n) < 1 || max(m, k, n) > 8192 || len(reply) != 16+4*m*n || len(x.b) != k*n {
		return false
	}
	for _, v := range x.b {
		if !(v >= -255 && v <= 255) || float32(int(v)) != v {
			return false
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if C.BLASSetThreading(C.BLAS_THREADING_SINGLE_THREADED) != 0 {
		return false
	}
	const batch = checkRows
	a := make([]float64, min(batch, m)*k)
	b := make([]float64, k*n)
	c := make([]float64, min(batch, m)*n)
	for i, v := range x.b {
		b[i] = float64(v)
	}
	progress := stage("checked rows", m)
	for start := 0; start < m; start += batch {
		h := min(batch, m-start)
		rows, err := source.read(start, h)
		if err != nil {
			return false
		}
		for i, v := range rows {
			if !(v >= -255 && v <= 255) || float32(int(v)) != v {
				return false
			}
			a[i] = float64(v)
		}
		C.cblas_dgemm(C.CblasRowMajor, C.CblasNoTrans, C.CblasNoTrans, C.int(h), C.int(n), C.int(k),
			1, (*C.double)(unsafe.Pointer(&a[0])), C.int(k), (*C.double)(unsafe.Pointer(&b[0])), C.int(n),
			0, (*C.double)(unsafe.Pointer(&c[0])), C.int(n))
		for i, v := range c[:h*n] {
			if float64(math.Float32frombits(word(reply, 4+start*n+i))) != v {
				return false
			}
		}
		progress.advance(start + h)
	}
	return true
}
