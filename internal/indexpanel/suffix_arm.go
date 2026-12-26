//go:build arm.6 && armprobe && suffixprobe && !purego

package indexpanel

//go:noescape
func suffixAsm(dst *int32, src *byte, w *uint32, n, op int)

func suffixNative(dst []int32, w []uint32, fix, patch []byte, kind SuffixMode) bool {
	if len(fix) > 0 {
		suffixAsm(&dst[0], &fix[0], &w[0], len(fix)/4, 3)
	}
	if len(patch) > 0 {
		width := [3]int{9, 7, 4}[kind]
		suffixAsm(&dst[0], &patch[0], &w[0], len(patch)/width, int(kind))
	}
	return true
}
