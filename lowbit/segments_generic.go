//go:build !arm64 || purego

package lowbit

func (p *SegmentedLeft) nativeSegments(dst []float32, x []int8, explicit []uint8) bool { return false }
