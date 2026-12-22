//go:build darwin && cgo && accelerate

package single

/*
#cgo LDFLAGS: -framework Accelerate
#define ACCELERATE_NEW_LAPACK
#include <Accelerate/Accelerate.h>
*/
import "C"
import "unsafe"

func initBLAS() {
	if C.BLASSetThreading(C.BLAS_THREADING_SINGLE_THREADED) != 0 {
		panic("cannot select single-thread BLAS")
	}
	checkBLAS()
}
func checkBLAS() {
	if C.BLASGetThreading() != C.BLAS_THREADING_SINGLE_THREADED {
		panic("BLAS threading is not single")
	}
}

// SGEMM computes C = A B with leading dimension lda for A and contiguous B,C.
var SGEMM = func(c, a, b []float32, m, k, n, lda int) {
	C.cblas_sgemm(C.CblasRowMajor, C.CblasNoTrans, C.CblasNoTrans, C.int(m), C.int(n), C.int(k), 1, (*C.float)(unsafe.Pointer(&a[0])), C.int(lda), (*C.float)(unsafe.Pointer(&b[0])), C.int(n), 0, (*C.float)(unsafe.Pointer(&c[0])), C.int(n))
}

// SGEMV computes y = A x allowing padding after each row of A.
var SGEMV = func(y, a, x []float32, m, k, lda int) {
	C.cblas_sgemv(C.CblasRowMajor, C.CblasNoTrans, C.int(m), C.int(k), 1, (*C.float)(unsafe.Pointer(&a[0])), C.int(lda), (*C.float)(unsafe.Pointer(&x[0])), 1, 0, (*C.float)(unsafe.Pointer(&y[0])), 1)
}
