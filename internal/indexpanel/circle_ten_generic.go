//go:build !armprobe && (purego || !arm64)

package indexpanel

func circleTenRows(*int32, *uint64, *uint16, *uint32, *uint32, int) {
	panic("no compact circle kernel")
}
