//go:build arm.6 && armprobe && paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe && stage23probe && !purego

package indexpanel

//go:noescape
func readReg23ARM(dst *byte, src *int8, rows int) uint32

func reg23(dst []byte, a []int8, m int) bool { return readReg23ARM(&dst[0], &a[0], m) != 0 }
