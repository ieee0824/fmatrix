//go:build (!arm && !arm64) || purego || (arm && !arm.6)

package fmatrix

func product(c, a, b []float32, m, k, n int, _ policy) { Blocked(c, a, b, m, k, n) }
