//go:build !arm64 || purego

package fmatrix

func (*AffineBytes) affineTiles([]float32, int, int) (int, int) { return 0, 0 }
