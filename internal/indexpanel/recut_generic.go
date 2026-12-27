//go:build (!armprobe && (!arm64 || purego)) || (recutprobe && armprobe)

package indexpanel

func recutNativeRules(w []uint32, program []byte) bool                                 { return false }
func recutNativeScan(dst []int32, w []uint32, rows []byte, width int, paged bool) bool { return false }
