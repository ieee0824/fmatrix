//go:build (!armprobe || elevenprobe) && (purego || (!(arm64 && !armprobe) && !(arm && arm.6 && armprobe)))

package indexpanel

func elevenRows(*int32, *int8, *uint32, *uint32, int, *uint16, *byte, *uint32) {
	panic("no eleven kernel")
}
