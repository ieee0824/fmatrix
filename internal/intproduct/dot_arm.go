//go:build arm.6 && !purego

package intproduct

//go:noescape
func wideDot(a, b *int32, n int) int64

func dot(a, b []int32) int64 {
	if len(a) == 0 {
		return 0
	}
	return wideDot(&a[0], &b[0], len(a))
}
