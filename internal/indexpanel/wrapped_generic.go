//go:build !armprobe && (purego || !arm64)

package indexpanel

func wrappedNative([]int32, *Union, []uint32, *wrapState, bool) bool { return false }
