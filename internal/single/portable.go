//go:build !darwin || !cgo || !accelerate

package single

func initBLAS()  {}
func checkBLAS() {}

var SGEMM func(c, a, b []float32, m, k, n, lda int)
var SGEMMAdd func(c, a, b []float32, m, k, n, lda int)
var SGEMV func(y, a, x []float32, m, k, lda int)
var BLASBatch func(c, a, b []float32, m, k, n, lda int, vector bool) func(int)
var BLASSequence func(c, a, b []float32, m, k, n, lda int, vector bool, count int) func(int)

var DoubleSequence func(c, a, b []float64, m, k, n, count int) func(int)
