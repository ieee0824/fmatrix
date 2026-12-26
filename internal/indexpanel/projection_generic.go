//go:build !armprobe && (purego || !arm64)

package indexpanel

func pairedNative([]int32, []byte, []uint32, int, int, int, int) int { return 0 }
func (p *Projection) pairedScan([]int32, []uint32) int               { return 0 }

func projectNative([]int32, []uint32, []uint32, int, *[5]int, *[5]int) bool { return false }
