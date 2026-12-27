//go:build (!armprobe || orderprobe) && (purego || (!(arm64 && !armprobe) && !(arm && arm.6 && armprobe)))

package indexpanel

func orderRows(*int32, *int8, *uint32, *uint32, int, *uint16, *byte) {
	panic("no order kernel")
}
