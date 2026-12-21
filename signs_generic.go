//go:build !arm64 || purego

package fmatrix

func (p *Signs) signTiles(c []float32, rows []uint32) int { return 0 }
