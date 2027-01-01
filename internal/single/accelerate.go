//go:build darwin && cgo && accelerate

package single

/*
#cgo LDFLAGS: -framework Accelerate
#define ACCELERATE_NEW_LAPACK
#include <Accelerate/Accelerate.h>
static void repeat_blas(int reps, int vector, float *c, float *a, float *b,
                        int m, int k, int n, int lda, int count) {
    for (int r=0; r<reps; ++r) {
        for (int j=0; j<count; ++j) {
            float *x=b+(size_t)j*k*n;
            if (vector) {
                cblas_sgemv(CblasRowMajor,CblasNoTrans,m,k,1,a,lda,x,1,0,c,1);
            } else {
                cblas_sgemm(CblasRowMajor,CblasNoTrans,CblasNoTrans,m,n,k,1,a,lda,x,n,0,c,n);
            }
        }
    }
}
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

// SGEMMAdd computes C += A B with the same layout as SGEMM.
// It is used only for explicit accumulation across depth panels.
var SGEMMAdd = func(c, a, b []float32, m, k, n, lda int) {
	C.cblas_sgemm(C.CblasRowMajor, C.CblasNoTrans, C.CblasNoTrans, C.int(m), C.int(n), C.int(k), 1, (*C.float)(unsafe.Pointer(&a[0])), C.int(lda), (*C.float)(unsafe.Pointer(&b[0])), C.int(n), 1, (*C.float)(unsafe.Pointer(&c[0])), C.int(n))
}

// SGEMV computes y = A x allowing padding after each row of A.
var SGEMV = func(y, a, x []float32, m, k, lda int) {
	C.cblas_sgemv(C.CblasRowMajor, C.CblasNoTrans, C.int(m), C.int(k), 1, (*C.float)(unsafe.Pointer(&a[0])), C.int(lda), (*C.float)(unsafe.Pointer(&x[0])), 1, 0, (*C.float)(unsafe.Pointer(&y[0])), 1)
}

// BLASBatch moves the timer loop across the cgo boundary without
// combining the calls or changing the matrices.
var BLASBatch = func(c, a, b []float32, m, k, n, lda int, vector bool) func(int) {
	return BLASSequence(c, a, b, m, k, n, lda, vector, 1)
}

// BLASSequence cycles through count different k by n matrices per
// iteration. No queries are combined into one wider GEMM.
var BLASSequence = func(c, a, b []float32, m, k, n, lda int, vector bool, count int) func(int) {
	if count <= 0 || n <= 0 || k <= 0 || k > len(b)/n/count || vector && n != 1 {
		panic("invalid BLAS sequence")
	}
	var v C.int
	if vector {
		v = 1
	}
	return func(reps int) {
		C.repeat_blas(C.int(reps), v, (*C.float)(unsafe.Pointer(&c[0])), (*C.float)(unsafe.Pointer(&a[0])), (*C.float)(unsafe.Pointer(&b[0])), C.int(m), C.int(k), C.int(n), C.int(lda), C.int(count))
	}
}
