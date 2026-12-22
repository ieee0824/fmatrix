//go:build cgo && accelerate

package main

/*
#cgo LDFLAGS: -framework Accelerate
#define ACCELERATE_NEW_LAPACK
#include <Accelerate/Accelerate.h>

// flags 1,2: pre-transposed left and right respectively.
// 4: separate GEMV per column. 8: contiguous temporary output,
// including its scatter into the caller's row-major matrix.
static void repeat_layout(int reps, int flags, float* c, float* a, float* b, float* tmp,
                          int m, int k, int n, int count, int panel) {
    const enum CBLAS_TRANSPOSE ta = (flags&1) ? CblasTrans : CblasNoTrans;
    const enum CBLAS_TRANSPOSE tb = (flags&2) ? CblasTrans : CblasNoTrans;
    const int lda = (flags&1) ? m : k;
    const int ldb = (flags&2) ? k : n;
    for (int r=0; r<reps; r++) {
        for (int q=0; q<count; q++) {
            float* x = b+(size_t)q*k*n;
            if (panel>0) {
                // Prepack A as transposed panels with their own pitch.
                for (int i=0; i<m; i+=panel) {
                    int height=(m-i<panel)?m-i:panel;
                    cblas_sgemm(CblasRowMajor,CblasTrans,CblasNoTrans,height,n,k,
                                1,a+(size_t)i*k,height,x,n,0,c+(size_t)i*n,n);
                }
            } else if (flags&4) {
                for (int j=0; j<n; j++) {
                    float* col = (flags&2) ? x+(size_t)j*k : x+j;
                    float* y = (flags&8) ? tmp : c+j;
                    cblas_sgemv(CblasRowMajor,ta,(flags&1)?k:m,(flags&1)?m:k,1,
                                a,lda,col,(flags&2)?1:n,0,y,(flags&8)?1:n);
                    if (flags&8) {
                        for (int i=0; i<m; i++) c[(size_t)i*n+j]=tmp[i];
                    }
                }
            } else {
                cblas_sgemm(CblasRowMajor,ta,tb,m,n,k,1,a,lda,x,ldb,0,c,n);
            }
        }
    }
}
*/
import "C"

import "unsafe"

func init() {
	alternateBLAS = func(c, a, b, tmp []float32, m, k, n, count, flags, panel int) func(int) {
		if panel < 0 || panel > 0 && flags != 1 {
			panic("invalid panel flags")
		}
		if m < 1 || k < 1 || n < 1 || count < 1 || m > len(c)/n || m > len(a)/k || k > len(b)/n/count || flags&8 != 0 && len(tmp) < m {
			panic("invalid BLAS layout")
		}
		ptr := func(x []float32) *C.float { return (*C.float)(unsafe.Pointer(unsafe.SliceData(x))) }
		return func(reps int) {
			C.repeat_layout(C.int(reps), C.int(flags), ptr(c), ptr(a), ptr(b), ptr(tmp),
				C.int(m), C.int(k), C.int(n), C.int(count), C.int(panel))
		}
	}
}
