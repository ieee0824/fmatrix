//go:build !arm64 || purego

package lowbit

func (p *SegmentedLeft) nativeSegments(dst []float32, x []int8, explicit []uint8) bool { return false }
func (p *SegmentedLeft) shortNative(dst []float32, x []int8, limit int) bool           { return false }
