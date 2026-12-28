//go:build !armprobe || (emitprobe && reclaimprobe && pairs512probe && (purego || !arm.6))

package indexpanel

func (*Emit) emitNative([]int32, []int8, []uint32) bool { return false }
