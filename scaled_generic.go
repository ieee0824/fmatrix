//go:build !arm64 || purego

package fmatrix

func (*ScaledBytes) byteTiles([]float32, int, int) (int, int) { return 0, 0 }
