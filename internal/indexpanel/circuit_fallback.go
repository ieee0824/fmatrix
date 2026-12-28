//go:build !armprobe || (circuitprobe && (purego || !arm.6))

package indexpanel

func (*Circuit) nativeCircuit([]int32, []int8, []uint32) bool { return false }
