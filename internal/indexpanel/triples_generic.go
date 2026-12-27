//go:build !armprobe && (purego || !arm64)

package indexpanel

func tripleSingles(*uint32, *int8)              { panic("no triple kernel") }
func tripleBlock(*uint32, *uint32, *int8, int)  { panic("no triple kernel") }
func tripleEight(*int32, *uint32, *uint32, int) { panic("no triple kernel") }
func tripleSeven(*int32, *uint32, *uint32, int) { panic("no triple kernel") }
