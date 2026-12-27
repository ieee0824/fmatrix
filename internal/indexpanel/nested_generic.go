//go:build (!armprobe || nestedprobe) && (purego || (!(arm64 && !armprobe) && !(arm && arm.6 && armprobe)))

package indexpanel

func nestedRows(*int32, *int8, *uint32, *uint32, int, int, *uint16, *byte) {
	panic("no nested kernel")
}
