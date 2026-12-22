//go:build !arm64 || purego

package residual

func vectorShift(dst, src []float32, x float32) int        { return 0 }
func vectorUpdate(dst, base, src []float32, x float32) int { return 0 }
