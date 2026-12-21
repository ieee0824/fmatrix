//go:build darwin && cgo && accelerate

package main

/*
#cgo LDFLAGS: -framework Accelerate
#define ACCELERATE_NEW_LAPACK
#include <Accelerate/Accelerate.h>
*/
import "C"
import "unsafe"

func initBLAS() {
	if C.BLASSetThreading(C.BLAS_THREADING_SINGLE_THREADED) != 0 {
		panic("cannot set Accelerate thread count")
	}
}

var accelerate = func(c, a, b []float32, m, k, n int) {
	C.cblas_sgemm(C.CblasRowMajor, C.CblasNoTrans, C.CblasNoTrans, C.int(m), C.int(n), C.int(k), 1, (*C.float)(unsafe.Pointer(&a[0])), C.int(k), (*C.float)(unsafe.Pointer(&b[0])), C.int(n), 0, (*C.float)(unsafe.Pointer(&c[0])), C.int(n))
}
