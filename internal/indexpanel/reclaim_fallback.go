//go:build !armprobe || (reclaimprobe && pairs512probe && (purego || !arm.6))

package indexpanel

func (*Reclaim) reclaimNative([]int32, []int8, []uint32) bool { return false }
