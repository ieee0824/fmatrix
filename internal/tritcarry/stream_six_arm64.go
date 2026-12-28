//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func sixStreamDot(dst *int32, z, b *int8, triples, singles, k int)

//go:noescape
func sixStreamMM(dst *int32, z, b *int8, triples, singles, k int)

// The caller has validated all dimensions and separated the last 1..9
// rows. Both readers take the original right, with no padded bytes.
func streamSix(dst []int32, z, b []int8, m, k, n, rows int) bool {
	triples, singles := 0, m/10
	if rows == 30 {
		triples, singles = singles/3, singles%3
	} else if rows != 10 {
		return false
	}
	switch {
	case n == 1 && cpu.ARM64.HasASIMDDP:
		sixStreamDot(&dst[0], &z[0], &b[0], triples, singles, k)
	case n == 2 && cpu.ARM64.HasI8MM:
		sixStreamMM(&dst[0], &z[0], &b[0], triples, singles, k)
	default:
		return false
	}
	return true
}
