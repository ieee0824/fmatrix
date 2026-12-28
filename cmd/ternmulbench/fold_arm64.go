//go:build (darwin || linux) && arm64 && !purego

package main

//go:noescape
func foldAdd(d, w *int32, count int)

func foldVector(d, w []int32) {
	if len(w) != len(d) {
		panic("invalid vector sum")
	}
	n := len(w) / 16 * 16
	if n > 0 {
		foldAdd(&d[0], &w[0], n)
	}
	for i := n; i < len(w); i++ {
		d[i] += w[i]
	}
}
