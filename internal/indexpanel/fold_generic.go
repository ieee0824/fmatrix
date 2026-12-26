//go:build !armprobe && (purego || !arm64)

package indexpanel

func subsetBlock(*uint32, *int8, int)                      { panic("no subset kernel") }
func subsetEnds(*uint32, *uint32, *uint32, int, int)       { panic("no ends kernel") }
func foldRows(*int32, *uint16, *uint32, *uint64, int, int) { panic("no fold kernel") }
