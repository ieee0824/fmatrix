//go:build !armprobe || (turnsprobe && (purego || !arm.6))

package indexpanel

func (*Turns) nativeTurns([]int32, []int8, []uint32, int, int) bool { return false }
