//go:build !armprobe && (purego || !arm64)

package indexpanel

const quartetVariants = false

func circleFourRows(*int32, *uint64, *uint16, *uint32, *uint64, *uint32, int, int) {
	panic("no four-rank kernel")
}
