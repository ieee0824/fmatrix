// Package tritright reorders a signed right operand into octets shared
// by the four-row and five-row ternary product implementations.
package tritright

// Pack transposes each eight-row group of b into n consecutive
// eight-element columns. The buffers must be disjoint and exactly k*n
// elements long. Invalid shapes return false without writing dst.
func Pack(dst, b []int8, k, n int) bool {
	if k < 128 || k%128 != 0 || (n != 4 && n != 6 && n != 8) || len(b)/n != k || len(b)%n != 0 || len(dst) != len(b) {
		return false
	}
	pack(dst, b, k, n)
	return true
}
