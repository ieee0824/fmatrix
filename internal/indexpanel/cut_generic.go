//go:build (!arm64 || purego) && !armprobe

package indexpanel

func cutNativeBuild([]uint32, []int8, []byte, []byte) bool { return false }
func cutNativeScan([]int32, []uint32, []byte, int) bool    { return false }
func cutNativeTriple([]int32, []uint32, []byte, bool) bool { return false }
func cutLUTNative([]int32, []uint32, []byte, int) bool     { return false }
