//go:build !arm64 || purego

package tritcarry

func scan28OK(z []int8) bool { return linear28OK(z) }
