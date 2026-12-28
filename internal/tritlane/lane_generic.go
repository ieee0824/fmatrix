//go:build !arm64 || purego

package tritlane

func packRows(dst []byte, a []int8, m int) bool          { return packGo(dst, a, m) }
func multiply(dst []int32, a []byte, b []int8, m int)    { mulGo(dst, a, b, m) }
func multiplyDup(dst []int32, a []byte, b []int8, m int) { mulGo(dst, a, b, m) }
