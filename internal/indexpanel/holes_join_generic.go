//go:build !armprobe && (purego || !arm64)

package indexpanel

func (*JoinedHoles) scan([]int32, []uint32) int { return 0 }
