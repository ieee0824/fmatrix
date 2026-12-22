//go:build cgo && accelerate

package main

/*
#cgo LDFLAGS: -framework Accelerate
#define ACCELERATE_NEW_LAPACK
#include <Accelerate/Accelerate.h>

static void repeat_gemm(int reps, double* c, double* a, double* b,
                        int m, int k, int n, int panel) {
    for (int r=0;r<reps;r++) {
        if (panel>0) {
            for (int i=0;i<m;i+=panel) {
                const int h=(m-i<panel)?m-i:panel;
                cblas_dgemm(CblasRowMajor,CblasTrans,CblasNoTrans,h,n,k,1,
                            a+(size_t)i*k,h,b,n,0,c+(size_t)i*n,n);
            }
        } else {
            cblas_dgemm(CblasRowMajor,CblasNoTrans,CblasNoTrans,m,n,k,
                        1,a,k,b,n,0,c,n);
        }
    }
}
*/
import "C"

import "unsafe"

func init() {
	dgemm = func(c, a, b []float64, m, k, n, step int) func(int) {
		if m < 1 || k < 1 || n < 1 || step < 0 || m > len(c)/n || m > len(a)/k || k > len(b)/n {
			panic("bad DGEMM dimensions")
		}
		ptr := func(v []float64) *C.double { return (*C.double)(unsafe.Pointer(&v[0])) }
		return func(reps int) {
			C.repeat_gemm(C.int(reps), ptr(c), ptr(a), ptr(b), C.int(m), C.int(k), C.int(n), C.int(step))
		}
	}
}
