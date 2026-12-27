//go:build !armprobe && (purego || !arm64)

package indexpanel

func (p *LookupHoles) scan([]int32, []uint32, int64) int { return 0 }

func (p *ScaledHoles) scan([]int32, []uint32, int64) int { return 0 }
