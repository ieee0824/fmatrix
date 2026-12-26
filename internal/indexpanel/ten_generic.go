//go:build (!armprobe || tenprobe) && (purego || (!(arm64 && !armprobe) && !(arm && arm.6 && armprobe)))

package indexpanel

func tenRows(*int32, *int8, *uint32, *uint32, int, *uint16, *uint16, *uint16, *uint16, *uint32) {
	panic("no ten kernel")
}
