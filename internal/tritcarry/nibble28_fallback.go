//go:build !arm64 || purego

package tritcarry

func nibble28OK(z []int8) bool { return linear28OK(z) }
