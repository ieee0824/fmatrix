//go:build !armprobe && (purego || !arm64)

package indexpanel

func (p *TightHoles) tightNative([]int32, []uint32, int64) int { return 0 }
