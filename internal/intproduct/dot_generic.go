//go:build !arm || !arm.6 || purego

package intproduct

func dot(a, b []int32) int64 {
	var s int64
	for i, x := range a {
		s += int64(x) * int64(b[i])
	}
	return s
}
