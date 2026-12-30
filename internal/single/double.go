//go:build darwin && cgo && accelerate

package single

/*
#cgo LDFLAGS: -framework Accelerate
#define ACCELERATE_NEW_LAPACK
#include <Accelerate/Accelerate.h>
static void repeat_blas64(int reps, double *c, double *a, double *b,
                           int m, int k, int n, int count) {
    for (int r=0; r<reps; ++r) {
        for (int j=0; j<count; ++j) {
            double *x=b+(size_t)j*k*n;
            if (n==1) {
                cblas_dgemv(CblasRowMajor,CblasNoTrans,m,k,1,a,k,x,1,0,c,1);
            } else {
                cblas_dgemm(CblasRowMajor,CblasNoTrans,CblasNoTrans,m,n,k,1,a,k,x,n,0,c,n);
            }
        }
    }
}
*/
import "C"
import (
	"math"
	"unsafe"
)

// DoubleSequence runs count different products per repetition.
// The caller must be on the thread locked by Start.
var DoubleSequence = func(c, a, b []float64, m, k, n, count int) func(int) {
	if min(m, k, n, count) <= 0 || max(m, k, n, count) > math.MaxInt32 || len(a)/m < k || len(b)/k/n < count || len(c)/m < n {
		panic("invalid double BLAS sequence")
	}
	return func(reps int) {
		if reps < 0 || reps > math.MaxInt32 {
			panic("invalid double BLAS repetitions")
		}
		C.repeat_blas64(C.int(reps), (*C.double)(unsafe.Pointer(&c[0])), (*C.double)(unsafe.Pointer(&a[0])), (*C.double)(unsafe.Pointer(&b[0])), C.int(m), C.int(k), C.int(n), C.int(count))
	}
}
